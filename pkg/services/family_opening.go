package services

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/models"
)

type OpeningRequest struct {
	Tidy    bool   `json:"tidy"`
	File    []byte `json:"file"`
	Confirm string `json:"confirm"`
}
type openingSummary struct {
	Hidden                                              int
	Date                                                string
	Assets, Debts, Net                                  string
	Problems                                            []string
	Preview                                             string
	Saved, Future                                       bool
	Skipped, Plans, Parents, Children, Reused, Existing int
	Accounts                                            []string
	Classes                                             []string
}

func openingYuan(v int64) string {
	if v < 0 {
		return "-" + openingYuan(-v)
	}
	return fmt.Sprintf("%d.%02d", v/100, v%100)
}

func (f *FamilySession) Opening(req OpeningRequest) (any, error) {
	if !f.me.Admin || f.me.Disabled || f.me.ReadOnly || f.me.Scope != "all" || f.me.FamilyId <= 0 {
		return nil, errFamilyDenied
	}
	if len(req.File) == 0 || len(req.File) > 2<<20 {
		return openingSummary{Problems: []string{"请选择 2 MB 以内的模板"}}, nil
	}
	id := f.me.FamilyId
	var members []models.FamilyMember
	if err := f.sess.Where("family_id=?", id).Find(&members); err != nil {
		return nil, err
	}
	p := parseOpening(req.File, members)
	if len(p.Problems) > 0 {
		return openingSummary{Problems: p.Problems}, nil
	}
	var accounts []models.Account
	if err := f.sess.Where("uid=? AND deleted=?", id, false).Find(&accounts); err != nil {
		return nil, err
	}
	var classes []models.TransactionCategory
	if err := f.sess.Where("uid=? AND deleted=?", id, false).Find(&classes); err != nil {
		return nil, err
	}
	s := openingSummary{Date: p.Date, Assets: openingYuan(p.Assets), Debts: openingYuan(p.Debts), Net: openingYuan(p.Assets - p.Debts), Skipped: p.Skipped, Plans: p.Plans, Existing: len(accounts), Future: p.Date > time.Now().In(familyZone).Format(time.DateOnly)}
	for _, a := range p.Accounts {
		for _, old := range accounts {
			if strings.EqualFold(strings.TrimSpace(old.Name), a.Request.Name) || (old.Extend != nil && strings.EqualFold(old.Extend.FamilyOpeningCode, a.Code)) {
				p.issue(a.Code + " · " + a.Request.Name + " 已存在，不能重复导入，请核对后将该行改为暂不建")
			}
		}
		s.Accounts = append(s.Accounts, fmt.Sprintf("%s · %s · %s · %s 元", a.Owner, a.Request.Name, a.Kind, openingYuan(a.Request.Opening)))
	}
	parentIDs := map[string]int64{}
	for i := range p.Classes {
		c := &p.Classes[i]
		q := c.Request
		label := c.Sheet + " · " + c.Section
		if c.Parent == "" {
			s.Parents++
		} else {
			s.Children++
			label += " / " + q.Name
		}
		if c.Parent == "" || parentIDs[c.Parent] != 0 {
			for _, old := range classes {
				if old.Type == q.Type && old.ParentCategoryId == parentIDs[c.Parent] && strings.EqualFold(strings.TrimSpace(old.Name), q.Name) {
					if old.Hidden || c.Existing != 0 {
						p.issue(label + " 已隐藏或名称冲突，请先核对")
					}
					c.Existing = old.CategoryId
					s.Reused++
					label += "（沿用已有设置）"
				}
			}
		}
		if c.Parent == "" {
			parentIDs[c.Code] = c.Existing
		}
		s.Classes = append(s.Classes, label)
	}
	if len(p.Problems) > 0 {
		return openingSummary{Problems: p.Problems}, nil
	}
	// Bind confirmation to the exact workbook, owner mapping, and matching categories.
	var hide []int64
	if req.Tidy && len(accounts) == 0 && len(p.Classes) > 0 {
		hide = starterRemainder(classes, p)
		if len(hide) > 0 {
			for _, model := range []any{new(models.Transaction), new(models.TransactionTemplate)} {
				used, e := f.sess.In("category_id", hide).Exist(model)
				if e != nil {
					return nil, e
				}
				if used {
					hide = nil
					break
				}
			}
		}
	}
	s.Hidden = len(hide)
	state, err := json.Marshal([]any{req.Tidy, hide, id, f.me.MemberId, sha256.Sum256(req.File), p, s.Existing})
	if err != nil {
		return nil, err
	}
	s.Preview = fmt.Sprintf("%x", sha256.Sum256(state))
	if req.Confirm == "" {
		return s, nil
	}
	if s.Future {
		return openingSummary{Problems: []string{"尚未到期初日，仅可预览"}}, nil
	}
	if req.Confirm != s.Preview {
		return openingSummary{Problems: []string{"文件、成员或账本状态已变化，请重新预览"}}, nil
	}
	// All writes use the caller's single WithFamily transaction.
	for _, c := range p.Classes {
		q := c.Request
		q.ParentId = parentIDs[c.Parent]
		key := c.Existing
		if key == 0 {
			v, e := f.SaveClass(q)
			if e != nil {
				return nil, e
			}
			key, e = strconv.ParseInt(v.(string), 10, 64)
			if e != nil {
				return nil, e
			}
		}
		if c.Parent == "" {
			parentIDs[c.Code] = key
		}
	}
	for _, a := range p.Accounts {
		if _, e := f.addAccount(a.Request, a.Code, a.Order); e != nil {
			return nil, e
		}
	}
	if err := f.checkCardSchedules(); err != nil {
		return nil, err
	}
	if len(hide) > 0 {
		n, e := f.sess.Where("uid=? AND hidden=? AND deleted=?", id, false, false).In("category_id", hide).Cols("hidden").Update(&models.TransactionCategory{Hidden: true})
		if e != nil {
			return nil, e
		}
		if n != int64(len(hide)) {
			return nil, errFamilyDenied
		}
	}
	s.Saved = true
	s.Preview = ""
	return s, nil
}

// Only the original, unedited starter set is eligible, before the first account.
// Keep matching paths and IDs. Hidden entries can be restored in settings.
func starterRemainder(classes []models.TransactionCategory, plan *openingPlan) []int64 {
	roots := map[int64]string{}
	expected := map[string]bool{}
	for i, list := range [][]string{{"收入", "工资收入", "存款利息", "其他收入", "保险赔付", "退保收入", "保险返还"}, {"支出", "日常", "书费", "餐饮", "交通", "学习"}, {"转账", "家庭转账", "账户互转"}} {
		base := fmt.Sprint(i+1) + "/" + list[0]
		expected[base] = true
		for _, child := range list[1:] {
			expected[base+"/"+child] = true
		}
	}
	if len(classes) != len(expected) {
		return nil
	}
	for _, c := range classes {
		if c.ParentCategoryId == 0 {
			roots[c.CategoryId] = fmt.Sprint(c.Type) + "/" + c.Name
		}
	}
	used := map[int64]bool{}
	for _, c := range plan.Classes {
		used[c.Existing] = true
	}
	var ids []int64
	for _, c := range classes {
		if c.Hidden || c.Deleted || c.Comment != "" || c.Color != "" || c.Icon != 0 || c.FamilyGroup != "" || c.FamilyFlow != "" || c.FamilyCustomIcon != "" || c.DisplayOrder != 0 || c.CreatedUnixTime != c.UpdatedUnixTime {
			return nil
		}
		path := roots[c.CategoryId]
		if c.ParentCategoryId != 0 {
			path = roots[c.ParentCategoryId] + "/" + c.Name
		}
		if !expected[path] {
			return nil
		}
		delete(expected, path)
		if !used[c.CategoryId] {
			ids = append(ids, c.CategoryId)
		}
	}
	slices.Sort(ids)
	return ids
}
