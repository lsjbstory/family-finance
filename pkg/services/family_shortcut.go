package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
)

type shortcutLock interface{ lockShortcutMember() }
type ShortcutManagement struct {
	ExpectedMember string   `json:"expectedMember,omitempty"`
	Action         string   `json:"action"`
	Accounts       []string `json:"accounts"`
}

func (ShortcutManagement) lockShortcutMember() {}

type shortcutAccess struct{ digest string }

func (shortcutAccess) lockShortcutMember() {}

type ShortcutChoice struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group,omitempty"`
}
type ShortcutOptions struct {
	MemberID      string           `json:"-"`
	Accounts      []ShortcutChoice `json:"accounts"`
	Categories    []ShortcutChoice `json:"categories"`
	Beneficiaries []ShortcutChoice `json:"beneficiaries"`
}

func shortcutHash(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func (f *FamilySession) shortcutAccounts(allowed []string) ([]ShortcutChoice, error) {
	accounts, _, err := f.visibleAccounts()
	if err != nil {
		return nil, err
	}
	result := []ShortcutChoice{}
	for _, a := range accounts {
		id := idText(a.AccountId)
		if a.Hidden || a.Type == models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS || (allowed != nil && !slices.Contains(allowed, id)) {
			continue
		}
		result = append(result, ShortcutChoice{ID: id, Name: a.Name})
	}
	return result, nil
}

func (f *FamilySession) ManageShortcut(r ShortcutManagement) (any, error) {
	if f.me.MemberId <= 0 || f.me.Scope != "all" || f.me.ReadOnly {
		return nil, errFamilyDenied
	}
	// Bind the confirmation to the member displayed by the client, even after a token refresh.
	if r.ExpectedMember != "" && r.ExpectedMember != idText(f.me.MemberId) {
		return nil, errFamilyDenied
	}
	var old models.FamilyShortcutGrant
	found, err := f.sess.Where("member_id=? AND uid=? AND family_id=?", f.me.MemberId, f.uid, f.me.FamilyId).Get(&old)
	if err != nil {
		return nil, err
	}
	if r.Action == "status" {
		// A member without a grant must receive an empty JSON array, not null.
		if old.Accounts == nil {
			old.Accounts = []string{}
		}
		accounts, err := f.shortcutAccounts(nil)
		return map[string]any{"memberId": idText(f.me.MemberId), "accounts": accounts, "selected": old.Accounts, "suffix": old.Suffix, "active": found && old.Expires > time.Now().Unix(), "expires": old.Expires}, err
	}
	if r.Action != "revoke" && r.Action != "issue" {
		return nil, errs.ErrParameterInvalid
	}
	if found {
		if _, err = f.sess.ID(f.me.MemberId).Delete(&models.FamilyShortcutGrant{}); err != nil {
			return nil, err
		}
	}
	if r.Action == "revoke" {
		return true, nil
	}
	if len(r.Accounts) == 0 || len(r.Accounts) > 500 {
		return nil, errFamilyDenied
	}
	accounts, err := f.shortcutAccounts(r.Accounts)
	if err != nil {
		return nil, err
	}
	if len(accounts) != len(r.Accounts) {
		return nil, errFamilyDenied
	}
	var key [32]byte
	if _, err = rand.Read(key[:]); err != nil {
		return nil, err
	}
	token := fmt.Sprintf("ffsc_%x", key)
	grant := models.FamilyShortcutGrant{MemberId: f.me.MemberId, Uid: f.uid, FamilyId: f.me.FamilyId, Accounts: r.Accounts, Digest: shortcutHash(token), Suffix: token[len(token)-6:], Expires: time.Now().AddDate(1, 0, 0).Unix()}
	if _, err = f.sess.Insert(&grant); err != nil {
		return nil, err
	}
	return map[string]any{"token": token, "suffix": grant.Suffix, "expires": grant.Expires}, nil
}

var shortcutBearer = regexp.MustCompile(`^Bearer ffsc_[a-f0-9]{64}$`)

// Resolve the member first, then recheck the grant after acquiring the member lock.
// No normal login claims are ever created for this token.
func UseShortcut(c core.Context, header string, expense *ShortcutExpense) (any, error) {
	if !shortcutBearer.MatchString(header) {
		return nil, errs.ErrInvalidToken
	}
	key := shortcutAccess{shortcutHash(strings.TrimPrefix(header, "Bearer "))}
	var grant models.FamilyShortcutGrant
	found, err := datastore.Container.UserDataStore.Query(c, 0).Where("digest=?", key.digest).Get(&grant)
	if err != nil || !found {
		return nil, errs.ErrInvalidToken
	}
	return WithFamily(c, grant.Uid, key, func(f *FamilySession, k shortcutAccess) (any, error) {
		if f.me.ReadOnly || f.me.MemberId <= 0 || f.me.Scope != "all" {
			return nil, errFamilyDenied
		}
		var current models.FamilyShortcutGrant
		ok, err := f.sess.Where("member_id=? AND family_id=? AND uid=? AND digest=? AND expires>?", f.me.MemberId, f.me.FamilyId, f.uid, k.digest, time.Now().Unix()).Get(&current)
		if err != nil || !ok || len(current.Accounts) == 0 {
			return nil, errs.ErrInvalidToken
		}
		ok, err = f.sess.Where("uid=? AND disabled=? AND deleted=?", f.uid, false, false).Exist(&models.User{})
		if err != nil || !ok {
			return nil, errFamilyDenied
		}
		choices, err := f.shortcutOptions(current.Accounts)
		if err != nil {
			return nil, err
		}
		if expense == nil {
			return choices, nil
		}
		return f.shortcutExpense(*expense, choices)
	})
}

func (f *FamilySession) shortcutOptions(allowed []string) (ShortcutOptions, error) {
	var out ShortcutOptions
	out.MemberID = idText(f.me.MemberId)
	var err error
	out.Accounts, err = f.shortcutAccounts(allowed)
	if err != nil {
		return out, err
	}
	var cats []models.TransactionCategory
	if err = f.sess.Where("uid=? AND deleted=? AND hidden=? AND type=?", f.me.FamilyId, false, false, models.CATEGORY_TYPE_EXPENSE).OrderBy("display_order, category_id").Find(&cats); err != nil {
		return out, err
	}
	parents := map[int64]string{}
	for _, cat := range cats {
		if cat.ParentCategoryId == 0 {
			parents[cat.CategoryId] = cat.Name
		}
	}
	for _, cat := range cats {
		if parent, ok := parents[cat.ParentCategoryId]; ok {
			out.Categories = append(out.Categories, ShortcutChoice{idText(cat.CategoryId), cat.Name, parent})
		}
	}
	var members []models.FamilyMember
	if err = f.sess.Where("family_id=? AND disabled=?", f.me.FamilyId, false).OrderBy("member_id").Find(&members); err != nil {
		return out, err
	}
	out.Beneficiaries = []ShortcutChoice{{ID: "-1", Name: "家庭共同"}}
	for _, m := range members {
		name := m.RealName
		if name == "" {
			name = m.Name
		}
		out.Beneficiaries = append(out.Beneficiaries, ShortcutChoice{ID: idText(m.MemberId), Name: name})
	}
	return out, nil
}

type ShortcutExpense struct {
	RequestID      string `json:"requestId"`
	AccountID      int64  `json:"accountId,string"`
	CategoryID     int64  `json:"categoryId,string"`
	BeneficiaryID  int64  `json:"beneficiaryId,string"`
	Amount         int64  `json:"amount"`
	OccurredAt     string `json:"occurredAt"`
	Comment        string `json:"comment"`
	AllowDuplicate bool   `json:"allowDuplicate"`
}

var shortcutRequestID = regexp.MustCompile(`^[A-Za-z0-9_-]{16,80}$`)

func choiceName(choices []ShortcutChoice, id int64) string {
	for _, item := range choices {
		if item.ID == idText(id) {
			return item.Name
		}
	}
	return ""
}
func (f *FamilySession) shortcutExpense(r ShortcutExpense, o ShortcutOptions) (any, error) {
	if r.BeneficiaryID == 0 {
		r.BeneficiaryID = -1
	}
	r.Comment = strings.TrimSpace(r.Comment)
	if !shortcutRequestID.MatchString(r.RequestID) || r.Amount <= 0 || r.Amount > 999999999999999 || len([]rune(r.Comment)) > 255 || r.OccurredAt < "2027-01-01T00:00" {
		return nil, errs.ErrParameterInvalid
	}
	if _, err := familyTime(familyMinute, r.OccurredAt); err != nil {
		return nil, err
	}
	cat := choiceName(o.Categories, r.CategoryID)
	if cat == "" || choiceName(o.Accounts, r.AccountID) == "" || choiceName(o.Beneficiaries, r.BeneficiaryID) == "" {
		return nil, errFamilyDenied
	}
	prefix := fmt.Sprintf("%d/%d/", f.me.FamilyId, f.me.MemberId)
	key := shortcutHash(prefix + r.RequestID)
	allow := r.AllowDuplicate
	r.AllowDuplicate = false
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	payload := shortcutHash(string(raw))
	var previous models.FamilyShortcutReceipt
	found, err := f.sess.ID(key).Get(&previous)
	if err != nil {
		return nil, err
	}
	if found {
		if previous.Payload != payload {
			return nil, errs.ErrParameterInvalid
		}
		return map[string]any{"recorded": true, "id": previous.EntryId, "replayed": true}, nil
	}
	fingerprint := shortcutHash(fmt.Sprintf("%s%d/%d/%s", prefix, r.AccountID, r.Amount, r.OccurredAt))
	if !allow {
		duplicate, err := f.sess.Where("fingerprint=?", fingerprint).Exist(&models.FamilyShortcutReceipt{})
		if err != nil {
			return nil, err
		}
		if duplicate {
			return map[string]any{"recorded": false, "duplicate": true}, nil
		}
	}
	id, err := f.AddEntry(models.FamilyEntryRequest{Kind: "expense", Amount: r.Amount, AccountId: r.AccountID, CategoryId: r.CategoryID, Category: cat, BeneficiaryId: r.BeneficiaryID, OccurredAt: r.OccurredAt, Comment: r.Comment})
	if err != nil {
		return nil, err
	}
	if err = f.checkCardSchedules(); err != nil {
		return nil, err
	}
	_, err = f.sess.Insert(&models.FamilyShortcutReceipt{RequestKey: key, Payload: payload, Fingerprint: fingerprint, EntryId: id.(string)})
	return map[string]any{"recorded": true, "id": id}, err
}
