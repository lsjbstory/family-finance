package services

import (
	"bytes"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/xuri/excelize/v2"
)

type openingClass struct {
	Code, Parent, Section, Sheet string
	Row                          int
	Request                      models.FamilyClassRequest
	Existing                     int64
}
type openingAccount struct {
	Code, Owner, Kind string
	Order             int32
	Request           models.FamilyAccountRequest
}
type openingPlan struct {
	Date           string
	Accounts       []openingAccount
	Classes        []openingClass
	Problems       []string
	Skipped, Plans int
	Assets, Debts  int64
}

var openingKinds = map[string][2]string{
	"手头现金": {"cash", "现金"}, "银行活期": {"bank", "借记账户"}, "电子钱包": {"wallet", "虚拟账户"},
	"定期存款": {"fixed", "定期存款"}, "货币基金": {"fund", "投资账户"}, "证券资产": {"securities", "投资账户"},
	"住房公积金": {"restricted", "储蓄账户"}, "应收款": {"receivable", "应收款项"}, "大额实物资产": {"property", "投资账户"},
	"信用卡": {"credit", "信用卡"}, "贷款本金": {"loan", "负债账户"}, "证券融资": {"margin", "负债账户"}, "应付款": {"payable", "负债账户"},
}
var openingMoney = regexp.MustCompile(`^[0-9]{1,13}(\.[0-9]{1,2})?$`)

// A numeric cell written by Excel may contain binary rounding noise.
// Only accept long decimal tails within 0.00000001 yuan of an exact cent.
var excelAmountTail = regexp.MustCompile(`^[0-9]{1,13}\.[0-9]{9,24}$`)

func normalizeExcelAmount(s string) string {
	if !excelAmountTail.MatchString(s) {
		return s
	}
	v, ok := new(big.Rat).SetString(s)
	if !ok {
		return s
	}
	rounded := v.FloatString(2)
	cents, _ := new(big.Rat).SetString(rounded)
	delta := new(big.Rat).Sub(v, cents)
	if delta.Abs(delta).Cmp(big.NewRat(1, 100000000)) < 0 {
		return rounded
	}
	return s
}

var openingRGB = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)
var openingPlaceholder = regexp.MustCompile(`待填|尾号[0-9]([）)]|$)`)

func (p *openingPlan) issue(s string) {
	if len(p.Problems) < 100 {
		p.Problems = append(p.Problems, s)
	}
}

type openingRow struct {
	p     *openingPlan
	sheet string
	n     int
	cells []string
}

func (r openingRow) at(col byte) string {
	i := int(col - 'A')
	if i >= len(r.cells) {
		return ""
	}
	return strings.TrimSpace(r.cells[i])
}
func (r openingRow) bad(col byte, msg string) {
	r.p.issue(fmt.Sprintf("%s %c%d · %s", r.sheet, col, r.n, msg))
}
func (r openingRow) name(col byte) string {
	s := r.at(col)
	if s == "" || utf8.RuneCountInString(s) > 32 || strings.ContainsAny(s, "\n\r\t") {
		r.bad(col, "请填 1 至 32 字的名称")
	}
	return s
}
func (r openingRow) integer(col byte, min, max int) int {
	n, e := strconv.Atoi(r.at(col))
	if e != nil || n < min || n > max {
		r.bad(col, fmt.Sprintf("请填 %d 至 %d 的整数", min, max))
		return 0
	}
	return n
}
func (r openingRow) amount(col byte) int64 {
	s := r.at(col)
	if !openingMoney.MatchString(s) {
		r.bad(col, "请填非负金额，最多两位小数，零余额填 0")
		return 0
	}
	a, b, _ := strings.Cut(s, ".")
	v, _ := strconv.ParseInt(a+(b + "00")[:2], 10, 64)
	return v
}
func (r openingRow) icon(col byte) *models.FamilyIcon {
	c := r.at(col + 1)
	if !openingRGB.MatchString(c) {
		r.bad(col+1, "颜色应为六位 RGB 代码")
	}
	return &models.FamilyIcon{Icon: int64(r.integer(col, 0, 9999)), Color: c}
}
func (r openingRow) enabled(col byte) bool {
	switch r.at(col) {
	case "启用":
		return true
	case "暂不建":
		r.p.Skipped++
	default:
		r.bad(col, "请选启用或暂不建")
	}
	return false
}

func (p *openingPlan) rows(f *excelize.File, sheet, cols string, headers map[byte]string) []openingRow {
	it, err := f.Rows(sheet)
	if err != nil {
		p.issue("缺少工作表 " + sheet)
		return nil
	}
	defer it.Close()
	var out []openingRow
	n := 0
	for it.Next() {
		n++
		if n > 505 {
			p.issue(sheet + " 超过 500 行数据限制")
			break
		}
		if n < 5 {
			continue
		}
		cells, e := it.Columns(excelize.Options{RawCellValue: true})
		if e != nil {
			p.issue(sheet + " 读取失败")
			break
		}
		r := openingRow{p, sheet, n, cells}
		if n == 5 {
			for col, label := range headers {
				if r.at(col) != label {
					r.bad(col, "应为「"+label+"」，请使用原模板列顺序")
				}
			}
			continue
		}
		filled := false
		for i := 0; i < len(cols); i++ {
			col := cols[i]
			if r.at(col) != "" {
				filled = true
			}
			cell := fmt.Sprintf("%c%d", col, n)
			if excelAmountTail.MatchString(r.at(col)) {
				kind, err := f.GetCellType(sheet, cell)
				if err == nil && (kind == excelize.CellTypeNumber || kind == excelize.CellTypeUnset) {
					cells[col-'A'] = normalizeExcelAmount(r.at(col))
				}
			}
			formula, e := f.GetCellFormula(sheet, cell)
			if e != nil || formula != "" {
				r.bad(col, "请填实际值，不可用公式")
			}
		}
		if filled {
			out = append(out, r)
		}
	}
	if it.Error() != nil || n < 5 {
		p.issue(sheet + " 工作表不完整")
	}
	return out
}

func parseOpening(data []byte, members []models.FamilyMember) (p *openingPlan) {
	p = &openingPlan{}
	defer func() {
		if recover() != nil {
			p = &openingPlan{Problems: []string{"文件损坏，请用原模板重新保存"}}
		}
	}()
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: 16 << 20, UnzipXMLSizeLimit: 16 << 20})
	if err != nil {
		p.issue("无法读取，请选择未加密的 FF-OPEN-1 .xlsx 文件")
		return
	}
	defer f.Close()
	settings := map[int]openingRow{}
	for _, r := range p.rows(f, "导入设置", "BC", map[byte]string{'B': "项目", 'C': "拟导入值"}) {
		settings[r.n] = r
	}
	if settings[6].at('C') != "FF-OPEN-1" || settings[8].at('C') != "CNY" {
		p.issue("请使用 FF-OPEN-1 人民币模板")
		return
	}
	p.Date = settings[7].at('C')
	if t, e := time.Parse(time.RFC3339Nano, p.Date); e == nil {
		p.Date = t.Format(time.DateOnly)
	}
	if d, e := strconv.Atoi(p.Date); e == nil && d >= 25569 && d < 2958466 {
		props, e := f.GetWorkbookProps()
		use1904 := e == nil && props.Date1904 != nil && *props.Date1904
		if t, e := excelize.ExcelDateToTime(float64(d), use1904); e == nil {
			p.Date = t.Format(time.DateOnly)
		}
	}
	if d, e := time.Parse(time.DateOnly, p.Date); e != nil || d.Year() < 1970 {
		p.issue("导入设置 C7 · 请填有效日期，如 2027-01-01")
	}
	owners := map[string]int64{"家庭共同": 0}
	names := map[string]string{"家庭共同": "家庭共同"}
	// Prefer stable member IDs, accepting both arbitrary names and legacy aliases.
	for _, m := range members {
		if m.Disabled || m.RealName == "" {
			continue
		}
		if _, ok := owners[m.RealName]; ok {
			p.issue("成员真实姓名重复或占用家庭共同")
			continue
		}
		owners[m.RealName] = m.MemberId
		names[m.RealName] = m.RealName
	}
	used := map[int64]bool{}
	for i := 9; i <= 11; i++ {
		r := settings[i]
		alias, name := r.at('B'), r.at('C')
		if name == "" {
			continue
		}
		id, ok := owners[name]
		if !ok || names[name] != name || id == 0 || used[id] {
			p.issue(fmt.Sprintf("导入设置 C%d · 请填写成员与权限中已设置的真实姓名，每人只填一次", i))
			continue
		}
		used[id] = true
		if alias != "" {
			if old, exists := owners[alias]; exists && old != id {
				p.issue("导入设置 · 成员名与别名冲突")
				continue
			}
			owners[alias] = id
			names[alias] = name
		}
	}
	ids := map[string]bool{}
	accounts := map[string]int{}
	seen := map[string]bool{}
	for _, r := range p.rows(f, "期初采集", "CDEFGIJKNOPQRSTUVW", map[byte]string{'C': "账户名称", 'D': "归属", 'E': "状态", 'F': "余额或欠款", 'G': "性质", 'I': "上级账户", 'J': "系统分类", 'K': "账户用途", 'N': "账户编号", 'O': "账单日", 'P': "还款日", 'Q': "额度（元）", 'R': "购入成本（元）", 'S': "全部可用", 'T': "可用上限（元）", 'U': "图标编号", 'V': "颜色代码", 'W': "排序"}) {
		code := r.name('N')
		if ids[code] {
			r.bad('N', "账户编号重复")
		}
		ids[code] = true
		if !r.enabled('E') {
			continue
		}
		kind := r.at('K')
		t := openingKinds[kind]
		if t[0] == "" || t[1] != r.at('J') {
			r.bad('K', "账户用途与系统分类不符")
		}
		owner, ok := owners[r.at('D')]
		if !ok {
			r.bad('D', "归属未匹配，请核对真实姓名或填写家庭共同")
		}
		a := models.FamilyAccountRequest{OwnerId: owner, OpeningDate: p.Date, AccountType: t[0], Opening: r.amount('F'), Group: r.name('I'), Appearance: r.icon('U')}
		a.Name = r.name('C')
		k := strings.ToLower(a.Name)
		if seen[k] || openingPlaceholder.MatchString(k) {
			r.bad('C', "名称重复或仍有待填内容")
		}
		seen[k] = true
		debt := t[1] == "负债账户" || t[0] == "credit"
		if debt {
			p.Debts += a.Opening
		} else {
			p.Assets += a.Opening
		}
		if (debt && r.at('G') != "负债") || (!debt && r.at('G') != "资产") {
			r.bad('G', "资产或负债性质不符")
		}
		if t[0] == "credit" {
			a.BillDay = r.integer('O', 1, 31)
			if r.at('P') != "" {
				a.DueDay = r.integer('P', 1, 31)
			}
			if r.at('Q') != "" {
				v := r.amount('Q')
				a.CreditLimit = &v
			}
		} else if r.at('O')+r.at('P')+r.at('Q') != "" {
			r.bad('O', "只有信用卡能填账单日、还款日或额度")
		}
		if r.at('R') != "" {
			a.Cost = r.amount('R')
			if t[0] != "property" {
				r.bad('R', "只有实物资产能填购入成本")
			}
		}
		if r.at('S')+r.at('T') != "" {
			if t[0] != "fund" || !oneOf(r.at('S'), "", "是", "否") {
				r.bad('S', "仅货币基金可填是或否")
			}
			a.Available = r.at('S') == "是"
			if r.at('T') != "" {
				v := r.amount('T')
				a.Limit = &v
				if v > a.Opening || a.Available {
					r.bad('T', "上限不能超过余额，全部可用时请留空")
				}
			}
		}
		accounts[code] = len(p.Accounts)
		p.Accounts = append(p.Accounts, openingAccount{code, names[r.at('D')], kind, int32(r.integer('W', 0, 99999)), a})
	}
	if len(p.Accounts) == 0 {
		p.issue("至少启用一个账户")
	}
	for _, r := range p.rows(f, "剩余分期", "BCDE", map[byte]string{'B': "账户编号", 'C': "剩余本金（元）", 'D': "剩余期数", 'E': "下一账单月"}) {
		i, ok := accounts[r.at('B')]
		if !ok || p.Accounts[i].Request.AccountType != "credit" {
			r.bad('B', "请关联启用的信用卡编号")
			continue
		}
		a := &p.Accounts[i].Request
		plan := models.FamilyOpeningPlan{Principal: r.amount('C'), Periods: r.integer('D', 1, 600), Bill: r.at('E')}
		if _, e := time.Parse("2006-01", plan.Bill); e != nil || plan.Bill+"-31" < p.Date {
			r.bad('E', "请填不早于期初月份的 YYYY-MM")
		}
		left := a.Opening
		for _, v := range a.Plans {
			left -= v.Principal
		}
		if plan.Principal < 1 || plan.Principal < int64(plan.Periods) || plan.Principal > left || len(a.Plans) >= 60 {
			r.bad('C', "请核对本金、期数及总欠款，每卡最多 60 笔")
		}
		a.Plans = append(a.Plans, plan)
		p.Plans++
	}
	p.readClasses(f)
	return
}
func oneOf(s string, values ...string) bool {
	for _, v := range values {
		if v == s {
			return true
		}
	}
	return false
}

func (p *openingPlan) readClasses(f *excelize.File) {
	ids := map[string]bool{}
	for i, sheet := range []string{"收入分类", "支出分类", "转账分类"} {
		parents := map[string]string{}
		seen := map[string]bool{}
		var children []openingClass
		for _, r := range p.rows(f, sheet, "BCDEFGHIJK", map[byte]string{'B': "编号", 'C': "上级编号", 'D': "一级分类", 'E': "二级分类", 'F': "收支分析", 'G': "现金流用途", 'H': "排序", 'I': "图标编号", 'J': "颜色代码", 'K': "状态"}) {
			code := r.name('B')
			if ids[code] {
				r.bad('B', "编号重复")
			}
			ids[code] = true
			if !r.enabled('K') {
				continue
			}
			parent, section := r.at('C'), r.name('D')
			q := models.FamilyClassRequest{Type: models.TransactionCategoryType(i + 1), Group: r.at('F'), Flow: r.at('G'), Order: int32(r.integer('H', 0, 99999)), Appearance: r.icon('I')}
			q.Name = section
			if parent == "" {
				if r.at('E')+q.Group+q.Flow != "" {
					r.bad('C', "二级分类必须填上级编号，一级行的分析及用途留空")
				}
				parents[code] = section
			} else {
				q.Name = r.name('E')
				if q.Group != "" && !((i == 0 && oneOf(q.Group, "稳定收入", "偶发收入")) || (i == 1 && oneOf(q.Group, "固定支出", "日常支出", "偶发支出"))) {
					r.bad('F', "收支分析与分类类型不符")
				}
				if !oneOf(q.Flow, "", "日常生活", "投资理财", "借贷", "大额资产", "往来", "其他资金调拨", "待核对") {
					r.bad('G', "现金流用途无效")
				}
			}
			key := parent + "\x00" + strings.ToLower(q.Name)
			if seen[key] {
				r.bad('D', "同级分类名称重复")
			}
			seen[key] = true
			c := openingClass{code, parent, section, sheet, r.n, q, 0}
			if parent == "" {
				p.Classes = append(p.Classes, c)
			} else {
				children = append(children, c)
			}
		}
		for _, c := range children {
			if parents[c.Parent] != c.Section {
				p.issue(fmt.Sprintf("%s C%d · 上级分类未启用或名称不一致", sheet, c.Row))
			}
			p.Classes = append(p.Classes, c)
		}
		if len(children) == 0 {
			p.issue(sheet + " 至少启用一个二级分类")
		}
	}
}
