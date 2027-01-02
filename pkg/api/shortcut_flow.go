package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/services"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type flowInput struct{ State, Answer, Amount, Date, Wallet, Item, Goods, Merchant, Hint string }
type flowDraft struct {
	Step        string
	Until       int64
	Expense     services.ShortcutExpense
	Suggestions []string
	Group       string

	Analyzed bool
}
type flowReply map[string]any

func problem(s string) flowReply { return flowReply{"kind": "error", "prompt": s} }

type flow struct {
	options services.ShortcutOptions
	header  string
	now     time.Time
	analyze func(recognitionInput) (any, error)
	submit  func(*services.ShortcutExpense) (any, error)
}

func ShortcutFlow(c *core.WebContext) (any, *errs.Error) {
	c.Header("Cache-Control", "no-store")
	var in flowInput
	if shortcutBody(c, &in) != nil {
		return nil, errs.ErrParameterInvalid
	}
	h := c.GetHeader("Authorization")
	raw, err := services.UseShortcut(c, h, nil)
	if err != nil {
		if err == errs.ErrInvalidToken {
			return problem("个人授权无效或已过期，请检查本人密钥。未提交。"), nil
		}
		return problem("读取授权或账户失败，请检查成员权限和服务状态。未提交。"), nil
	}
	o := raw.(services.ShortcutOptions)
	f := flow{o, h, time.Now().In(time.FixedZone("CST", 28800)), func(r recognitionInput) (any, error) {
		key := os.Getenv("FF_SHORTCUT_DEEPSEEK_KEY")
		if key == "" || !allowRecognition(fmt.Sprintf("%x", sha256.Sum256([]byte(h)))) {
			return nil, errs.ErrOperationFailed
		}
		return recognize(c.Request.Context(), recognitionClient, key, r, o)
	}, func(e *services.ShortcutExpense) (any, error) { return services.UseShortcut(c, h, e) }}
	return f.next(in), nil
}

// A restart invalidates outstanding confirmations. Never persist receipts or bearer keys here.
var flowSecret = rand.Text()

func (f flow) tag(b []byte) []byte {
	m := hmac.New(sha256.New, []byte(flowSecret))
	m.Write([]byte(f.header))
	options, _ := json.Marshal(f.options)
	m.Write(options)
	m.Write(b)
	return m.Sum(nil)
}
func (f flow) seal(d flowDraft) string {
	b, err := json.Marshal(d)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(append(f.tag(b), b...))
}
func (f flow) open(s string, d *flowDraft) bool {
	b, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil && len(b) > 32 && hmac.Equal(b[:32], f.tag(b[32:])) && json.Unmarshal(b[32:], d) == nil && d.Until > f.now.Unix()
}

var moneyLine = regexp.MustCompile(`^([0-9]{1,8})[.,，．]([0-9]{2})$`)
var moneyPrefix = regexp.MustCompile(`^(实付金额|实付|实际支付|支付金额|付款金额|实际付款|[-−－–—])[\s:：¥￥]*`)

func cents(s string) int64 {
	m := moneyLine.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	return flowID(m[1] + m[2])
}
func flowID(s string) int64 {
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil {
		return 0
	}
	return n
}
func decimal(n int64) string { return fmt.Sprintf("%d.%02d", n/100, n%100) }

const minuteFormat = "2006-01-02T15:04"

var dateParts = regexp.MustCompile(`(20\d\d)[年./-](\d{1,2})[月./-](\d{1,2})日?[\sT]+(\d{1,2}):(\d\d)(:[0-5]\d)?`)

func receiptDate(s string, now time.Time) string {
	matches := dateParts.FindAllStringSubmatch(s, 2)
	if len(matches) == 1 {
		m := matches[0]
		v := fmt.Sprintf("%s-%02d-%02dT%02d:%s", m[1], flowID(m[2]), flowID(m[3]), flowID(m[4]), m[5])
		if _, err := time.Parse(minuteFormat, v); err == nil {
			return v
		}
	}
	return now.Format(minuteFormat)
}

var cardEnd = regexp.MustCompile(`银行[^()（）]{0,6}[(（]([0-9]{4})[)）]`)

func accountHint(s string, options []services.ShortcutChoice) int64 {
	s = strings.Join(strings.Fields(s), "")
	var result int64
	if match := cardEnd.FindStringSubmatch(s); match != nil {
		if len(cardEnd.FindAllString(s, 2)) != 1 {
			return 0
		}
		for _, a := range options {
			if strings.HasSuffix(a.Name, match[1]) {
				if result != 0 {
					return 0
				}
				result = flowID(a.ID)
			}
		}
	}
	for _, hint := range []string{"花呗", "余额宝", "零钱通", "微信零钱", "支付宝余额", "白条"} {
		if !strings.Contains(s, hint) {
			continue
		}
		for _, a := range options {
			if strings.Contains(a.Name, hint) {
				if result != 0 && result != flowID(a.ID) {
					return 0
				}
				result = flowID(a.ID)
			}
		}
	}
	return result
}
func choiceLabel(c services.ShortcutChoice) string {
	if c.Group != "" {
		return c.Group + " / " + c.Name
	}
	return c.Name
}
func labelFor(xs []services.ShortcutChoice, id int64) string {
	for _, x := range xs {
		if flowID(x.ID) == id {
			return choiceLabel(x)
		}
	}
	return ""
}
func (f flow) list(d flowDraft) ([]string, []int64) {
	var xs []services.ShortcutChoice
	switch d.Step {
	case "修改账户":
		xs = f.options.Accounts
	case "修改受益人":
		xs = f.options.Beneficiaries
	case "修改分类":
		seen := map[string]bool{}
		for _, id := range d.Suggestions {
			if d.Group != "" {
				break
			}
			for _, x := range f.options.Categories {
				if id == x.ID && !seen[id] {
					xs = append(xs, x)
					seen[id] = true
				}
			}
		}
		for _, x := range f.options.Categories {
			if len(f.options.Categories) > 12 && d.Group == "" {
				if !seen["group:"+x.Group] {
					xs = append(xs, services.ShortcutChoice{Name: "展开 · " + x.Group})
					seen["group:"+x.Group] = true
				}
			} else if d.Group == x.Group || (d.Group == "" && !seen[x.ID]) {
				xs = append(xs, x)
			}
		}
	}
	var names []string
	var ids []int64
	for i, x := range xs {
		names = append(names, fmt.Sprintf("%d. %s", i+1, choiceLabel(x)))
		ids = append(ids, flowID(x.ID))
	}
	return names, ids
}

const confirm = "确认这笔支出"
const again = "确认另一笔支出"

var edits = []string{"修改账户", "修改分类", "修改受益人", "修改金额", "修改时间", "修改备注"}
var privateID = regexp.MustCompile(`[\p{Han}][A-Za-z][A-Za-z0-9]{5,6}|【[^】]*】|\*[\p{Han}]{1,3}`)

func (f flow) next(in flowInput) flowReply {
	var d flowDraft
	a := strings.TrimSpace(in.Answer)
	o := f.options
	e := &d.Expense
	invalid := problem("核对已失效或选项已变化，请重新识别。未提交。")
	if len(o.Accounts) == 0 || len(o.Categories) == 0 {
		return problem("没有可用的扣款账户或支出分类。未提交。")
	}
	if in.State == "start" {
		if a != "start" {
			return invalid
		}
		d.Until = f.now.Add(10 * time.Minute).Unix()
		e.RequestID = rand.Text()
		e.BeneficiaryID = -1
		e.AccountID = accountHint(in.Wallet, o.Accounts)
		e.Amount = cents(strings.TrimSpace(strings.TrimSuffix(moneyPrefix.ReplaceAllString(strings.TrimSpace(in.Amount), ""), "元")))
		e.OccurredAt = receiptDate(in.Date, f.now)
		for _, s := range []string{in.Item, in.Goods, in.Merchant, in.Hint} {
			e.Comment = strings.Join(strings.FieldsFunc(strings.TrimSpace(strings.TrimPrefix(s, "·")), func(r rune) bool { return r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' }), "")
			if e.Comment != "" {
				break
			}
		}
	} else {
		if !f.open(in.State, &d) {
			return invalid
		}
		switch d.Step {
		case "核对", "重复":
			if (d.Step == "核对" && a == confirm) || (d.Step == "重复" && a == again) {
				e.AllowDuplicate = d.Step == "重复"
				raw, err := f.submit(e)
				r, _ := raw.(map[string]any)
				id, _ := r["id"].(string)
				if err == nil && r["recorded"] == true && flowID(id) > 0 {
					return flowReply{"kind": "done", "id": id}
				}
				if err == nil && r["duplicate"] == true && r["recorded"] == false && !e.AllowDuplicate {
					d.Step = "重复"
					return flowReply{"kind": "pick", "prompt": "已有相似记录，确定是另一笔？", "choices": []string{"取消", again}, "state": f.seal(d)}
				}
				return problem("无法确认是否已入账，请先查账，勿重复提交。")
			}
			if d.Step == "重复" {
				return invalid
			}
			ok := false
			for _, x := range edits {
				if a == x {
					ok = true
				}
			}
			if !ok {
				return invalid
			}
			d.Step = a
		case "修改金额":
			e.Amount = cents(a)
			d.Step = ""
		case "修改时间":
			e.OccurredAt = strings.ReplaceAll(a, " ", "T")
			d.Step = ""
		case "修改备注":
			e.Comment = a
			d.Step = ""
		case "修改账户", "修改受益人", "修改分类":
			names, ids := f.list(d)
			var id int64
			for i, n := range names {
				if n == a {
					id = ids[i]
					if id == 0 && d.Step == "修改分类" && d.Group == "" {
						_, group, ok := strings.Cut(n, "展开 · ")
						if !ok || group == "" {
							return invalid
						}
						d.Group = group
						choices, _ := f.list(d)
						return flowReply{"kind": "pick", "state": f.seal(d), "prompt": d.Group, "choices": choices}
					}
				}
			}
			if id == 0 {
				return invalid
			}
			switch d.Step {
			case "修改账户":
				e.AccountID = id
			case "修改分类":
				e.CategoryID = id
				d.Group = ""
			case "修改受益人":
				e.BeneficiaryID = id
			}
			d.Step = ""
		default:
			return invalid
		}
	}
	if d.Step == "" {
		if e.Amount <= 0 {
			d.Step = "修改金额"
		} else if _, err := time.Parse(minuteFormat, e.OccurredAt); err != nil || e.OccurredAt < "2027-01-01T00:00" || e.OccurredAt > f.now.Format(minuteFormat) {
			d.Step = "修改时间"
		} else if len([]rune(e.Comment)) > 255 {
			d.Step = "修改备注"
		} else if e.AccountID <= 0 {
			d.Step = "修改账户"
		} else if e.CategoryID <= 0 {
			if !d.Analyzed {
				d.Analyzed = true
				raw, err := f.analyze(recognitionInput{Roles: map[string]string{o.MemberID: "本人"}, Text: "实付 " + decimal(e.Amount) + " 元\n商品说明 " + privateID.ReplaceAllString(e.Comment, "[隐藏]"), Fen: e.Amount, Account: strconv.FormatInt(e.AccountID, 10)})
				r, _ := raw.(map[string]any)
				if err == nil && r["needsConfirmation"] == true {
					person, _ := r["beneficiaryId"].(string)
					if person == o.MemberID && flowID(person) > 0 && labelFor(o.Beneficiaries, flowID(person)) != "" {
						e.BeneficiaryID = flowID(person)
					}
					d.Suggestions, _ = r["categoryIds"].([]string)
					if len(d.Suggestions) > 0 && labelFor(o.Categories, flowID(d.Suggestions[0])) != "" {
						e.CategoryID = flowID(d.Suggestions[0])
					}
				}
			}
			if e.CategoryID <= 0 {
				d.Step = "修改分类"
			}
		}
	}
	if d.Step == "" {
		d.Step = "核对"
		summary := fmt.Sprintf("¥%s · %s\n%s → %s\n%s · %s", decimal(e.Amount), labelFor(o.Categories, e.CategoryID), labelFor(o.Accounts, e.AccountID), labelFor(o.Beneficiaries, e.BeneficiaryID), strings.ReplaceAll(e.OccurredAt, "T", " "), e.Comment)
		return flowReply{"kind": "pick", "state": f.seal(d), "prompt": summary, "choices": append(append([]string{confirm}, edits...), "取消")}
	}
	names, _ := f.list(d)
	if len(names) > 0 {
		return flowReply{"kind": "pick", "state": f.seal(d), "prompt": d.Step, "choices": names}
	}
	value := e.Comment
	prompt := "备注（最多255字）"
	if d.Step == "修改时间" {
		value = strings.ReplaceAll(e.OccurredAt, "T", " ")
		prompt = "支付时间（年-月-日 时:分）"
	}
	if d.Step == "修改金额" {
		value = decimal(e.Amount)
		prompt = "请核对单笔实付金额，保留两位小数"
	}
	return flowReply{"kind": "input", "state": f.seal(d), "prompt": prompt, "value": value}
}
