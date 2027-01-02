package api

import (
	"github.com/mayswind/ezbookkeeping/pkg/services"
	"github.com/stretchr/testify/require"
	"strconv"
	"testing"
	"time"
)

func TestShortcutFlow(t *testing.T) {
	for _, member := range []string{"11", "12"} {
		t.Run(member, func(t *testing.T) {
			o := services.ShortcutOptions{MemberID: member, Accounts: []services.ShortcutChoice{{ID: member, Name: "测试.支付宝花呗"}, {ID: "32", Name: "钱包"}}, Categories: []services.ShortcutChoice{{ID: "41", Group: "日用", Name: "餐饮"}, {ID: "42", Group: "出行", Name: "停车"}}, Beneficiaries: []services.ShortcutChoice{{ID: "-1", Name: "家庭共同"}, {ID: member, Name: "本人"}}}
			var writes []services.ShortcutExpense
			f := flow{o, "fiction-" + member, time.Date(2028, 4, 3, 15, 0, 0, 0, time.UTC), func(r recognitionInput) (any, error) {
				require.Equal(t, member, r.Account)
				require.NotContains(t, r.Text, "TEST")
				require.Equal(t, int64(8635), r.Fen)
				return map[string]any{"needsConfirmation": true, "categoryIds": []string{"42"}}, nil
			}, func(e *services.ShortcutExpense) (any, error) {
				writes = append(writes, *e)
				if !e.AllowDuplicate {
					return map[string]any{"duplicate": true, "recorded": false}, nil
				}
				return map[string]any{"recorded": true, "id": "801"}, nil
			}}
			in := flowInput{State: "start", Answer: "start", Amount: "− 86,35", Item: "·【TEST】停车\n费", Wallet: "付款方式 花 呗", Date: "支付时间 2028-4-2 8:05:39"}
			r := f.next(in)
			require.Contains(t, r["prompt"], "2028-04-02 08:05")
			require.Contains(t, r["prompt"], "【TEST】停车费")
			require.Contains(t, r["prompt"], "家庭共同")
			step := func(x flowReply, s string) flowReply { return f.next(flowInput{State: x["state"].(string), Answer: s}) }
			for _, change := range []string{"取消", "伪造"} {
				require.Equal(t, "error", step(r, change)["kind"])
			}
			saved := f
			f.header = "different"
			require.Equal(t, "error", step(r, confirm)["kind"])
			f = saved
			f.now = f.now.Add(time.Hour)
			require.Equal(t, "error", step(r, confirm)["kind"])
			f = saved
			require.Equal(t, "error", f.next(flowInput{State: r["state"].(string) + "!", Answer: confirm})["kind"])
			for _, change := range edits {
				edit := step(r, change)
				var value string
				if edit["kind"] == "pick" {
					value = edit["choices"].([]string)[1]
				} else {
					value = map[string]string{"修改时间": "2028-04-02 09:10", "修改金额": "22.65", "修改备注": "新商品"}[change]
				}
				r = step(edit, value)
				require.Equal(t, "pick", r["kind"])
			}
			require.Contains(t, r["prompt"], "新商品")
			require.Contains(t, r["prompt"], "22.65")
			require.Contains(t, r["prompt"], "09:10")
			r = f.next(in)
			require.Empty(t, writes)
			duplicate := step(r, confirm)
			require.Len(t, writes, 1)
			require.Equal(t, flowID(member), writes[0].AccountID)
			require.Equal(t, int64(42), writes[0].CategoryID)
			require.Equal(t, "error", step(duplicate, confirm)["kind"])
			require.Equal(t, "done", step(duplicate, again)["kind"])
			require.Equal(t, writes[0].RequestID, writes[1].RequestID)
			f.submit = func(e *services.ShortcutExpense) (any, error) {
				return map[string]any{"recorded": true, "id": "0"}, nil
			}
			require.Equal(t, "error", step(r, confirm)["kind"])
			in.Wallet = ""
			in.Date = ""
			in.Amount = ""
			f.analyze = func(recognitionInput) (any, error) { return nil, nil }
			r = f.next(in)
			require.Equal(t, "input", r["kind"])
			r = step(r, "9.00")
			require.Equal(t, "修改账户", r["prompt"])
			r = step(r, r["choices"].([]string)[0])
			require.Equal(t, "修改分类", r["prompt"])
			r = step(r, r["choices"].([]string)[0])
			require.Contains(t, r["prompt"], "2028-04-03 15:00")
			for i := int64(100); i < 120; i++ {
				f.options.Categories = append(f.options.Categories, services.ShortcutChoice{ID: strconv.FormatInt(i, 10), Name: "测试", Group: "其它"})
			}
			require.Equal(t, "error", step(r, confirm)["kind"])
			in.Amount = "实付 12.88"
			in.Wallet = "花呗"
			groups := f.next(in)
			require.Len(t, groups["choices"], 3)
			children := step(groups, groups["choices"].([]string)[1])
			require.Len(t, children["choices"], 1)
			require.Contains(t, step(children, children["choices"].([]string)[0])["prompt"], "停车")
		})
	}
}
