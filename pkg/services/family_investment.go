package services

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

var errFamilyBroker = errs.NewNormalError(errs.NormalSubcategoryUser, 41, http.StatusBadRequest, "check broker balances, composition and statement time")
var errFamilyTrades = errs.NewNormalError(errs.NormalSubcategoryUser, 42, http.StatusBadRequest, "check trade reference, opening, quantity and date")

// Both ordinary valuation edits and paired statements must recheck the
// displayed minute in the write transaction, including backdated movements.
func (f *FamilySession) checkFamilyBalance(id, millis, exclude, change, verified int64) error {
	var prior []models.Transaction
	end := millis/60000*60000 + 60000
	if err := f.sess.Cols("type", "amount").Where("uid=? AND deleted=? AND account_id=? AND transaction_time<? AND transaction_id<>?", f.me.FamilyId, false, id, end, exclude).Find(&prior); err != nil {
		return err
	}
	balance := change
	for _, row := range prior {
		amount := row.Amount
		if row.Type == models.TRANSACTION_DB_TYPE_EXPENSE || row.Type == models.TRANSACTION_DB_TYPE_TRANSFER_OUT {
			amount = -amount
		}
		var ok bool
		balance, ok = utils.AddInt64(balance, amount)
		if !ok {
			return errs.ErrNumericOverflow
		}
	}
	if balance != verified {
		return errFamilyConflict
	}
	return nil
}

func (f *FamilySession) Broker(r models.FamilyBrokerRequest) (any, error) {
	if f.me.Scope != "all" || f.me.ReadOnly {
		return nil, errFamilyDenied
	}
	if r.UndoId != 0 {
		return f.undoBroker(r)
	}
	at, err := familyTime(familyMinute, r.OccurredAt)
	if err != nil {
		return nil, err
	}
	b := r.Broker
	if b == nil || b.Net == nil || r.Assets-b.Debt != *b.Net || (b.MarginId == 0 && (b.Debt != 0 || r.ExpectedDebt != 0)) {
		return nil, errFamilyBroker
	}
	if err = f.canWrite(r.AccountId, b.MarginId, at.Unix()); err != nil {
		return nil, err
	}
	var sum int64
	for _, v := range r.Holdings {
		sum += v
	}
	if sum > r.Assets || (b.Market != nil && (*b.Market+r.Holdings["证券现金"] > r.Assets || *b.Market < r.Holdings["股票"]+r.Holdings["ETF"])) {
		return nil, errFamilyBroker
	}
	// Include postings made without an explicit time, even if they have
	// nonzero seconds inside the selected minute.
	var last models.Transaction
	found, err := f.sess.Cols("transaction_time").Where("uid=? AND deleted=? AND transaction_time>=? AND transaction_time<?",
		f.me.FamilyId, false, at.UnixMilli(), at.Add(time.Minute).UnixMilli()).In("account_id", []int64{r.AccountId, b.MarginId}).
		OrderBy("transaction_time desc").Limit(1).Get(&last)
	if err != nil {
		return nil, err
	}
	postTime := at.Unix()
	if found {
		postTime = utils.GetUnixTimeFromTransactionTime(last.TransactionTime)
	}
	batch := uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
	if batch <= 0 {
		return nil, errs.ErrSystemIsBusy
	}
	post := func(id int64, typ string, expected, verified int64) error {
		account, err := f.account(id)
		if err != nil {
			return err
		}
		if account.Hidden || account.FamilyType != typ {
			return errFamilyBroker
		}
		// An earlier statement cannot silently invalidate a later verification.
		if err := f.checkLaterStatement(id, at.UnixMilli()); err != nil {
			return err
		}
		if err := f.checkFamilyBalance(id, at.UnixMilli(), 0, 0, expected); err != nil {
			return err
		}
		change := verified - expected
		if change > models.MaximumTransactionAmount || change < models.MinimumTransactionAmount {
			return errFamilyBroker
		}
		detail := &models.FamilyDetails{Operation: "broker", Effect: "profit", Verified: &verified}
		category := "证券负债核对"
		if typ == "securities" {
			detail.Broker, detail.Holdings = b, r.Holdings
			category = "证券资产核对"
		}
		cid, err := f.category(models.TRANSACTION_DB_TYPE_INCOME, category)
		if err != nil {
			return err
		}
		row := models.Transaction{AccountId: id, CategoryId: cid, Type: models.TRANSACTION_DB_TYPE_INCOME, FamilyDetails: detail, FamilyBatch: batch, Amount: change}
		return f.post(&row, postTime)
	}
	if err = post(r.AccountId, "securities", r.Expected, r.Assets); err != nil {
		return nil, err
	}
	if b.MarginId != 0 {
		if err = post(b.MarginId, "margin", -r.ExpectedDebt, -b.Debt); err != nil {
			return nil, err
		}
	}
	return idText(batch), nil
}

func (f *FamilySession) checkLaterStatement(id, from int64) error {
	var later []models.Transaction
	if err := f.sess.Cols("family_details").Where("uid=? AND account_id=? AND type=? AND deleted=? AND transaction_time>=?", f.me.FamilyId, id, models.TRANSACTION_DB_TYPE_INCOME, false, from).Find(&later); err != nil {
		return err
	}
	for _, t := range later {
		if t.FamilyDetails != nil && t.FamilyDetails.Effect == "profit" {
			return errFamilyBroker
		}
	}
	return nil
}

func (f *FamilySession) undoBroker(r models.FamilyBrokerRequest) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	var rows []models.Transaction
	if err := f.sess.Where("uid=? AND family_batch=? AND deleted=?", f.me.FamilyId, r.UndoId, false).Find(&rows); err != nil {
		return nil, err
	}
	matched := false
	for _, row := range rows {
		if row.FamilyDetails == nil || row.FamilyDetails.Operation != "broker" {
			return nil, errFamilyDenied
		}
		if row.AccountId == r.AccountId && row.FamilyDetails.Broker != nil {
			matched = true
		}
		if err := f.checkLaterStatement(row.AccountId, row.TransactionTime+1); err != nil {
			return nil, err
		}
	}
	if !matched {
		return nil, errFamilyConflict
	}
	for _, row := range rows {
		if err := Transactions.deleteTransaction(f.ctx, f.sess, f.me.FamilyId, row.TransactionId); err != nil {
			return nil, err
		}
	}
	return true, nil
}

// Trades explain holdings only. Never post their amounts a second time.
func (f *FamilySession) Trades(r models.FamilyTradesRequest) (any, error) {
	if f.me.ReadOnly || f.me.MemberId == 0 || (r.RemoveRef != "" && !f.me.Admin) {
		return nil, errFamilyDenied
	}
	_, starts, err := f.visibleAccounts()
	if err != nil {
		return nil, err
	}
	start, ok := starts[r.AccountId]
	if !ok {
		return nil, errFamilyDenied
	}
	a, err := f.account(r.AccountId)
	if err != nil {
		return nil, err
	}
	if a.Hidden || a.FamilyType != "securities" || (len(r.Trades) == 0) == (r.RemoveRef == "") {
		return nil, errFamilyTrades
	}
	if a.Extend == nil {
		a.Extend = &models.AccountExtend{}
	}
	x := a.Extend
	if r.Revision != x.FamilyTradeVersion {
		return nil, errFamilyConflict
	}
	rows := x.FamilyTrades
	if r.RemoveRef != "" {
		i := slices.IndexFunc(rows, func(t models.FamilyTrade) bool { return t.Ref == r.RemoveRef })
		if i < 0 {
			return nil, errFamilyTrades
		}
		rows = slices.Delete(rows, i, i+1)
	}
	refs := map[string]models.FamilyTrade{}
	for _, t := range rows {
		refs[t.Ref] = t
	}
	for _, t := range r.Trades {
		t.Code = strings.ToUpper(strings.TrimSpace(t.Code))
		t.Ref = strings.TrimSpace(t.Ref)
		if old, exists := refs[t.Ref]; exists {
			if old.Cost != nil && t.Cost != nil && *old.Cost == *t.Cost {
				old.Cost = t.Cost
			}
			if old != t {
				return nil, errFamilyTrades
			}
			continue
		}
		refs[t.Ref] = t
		rows = append(rows, t)
	}
	if len(rows) == len(x.FamilyTrades) {
		return 0, nil
	}
	slices.SortStableFunc(rows, func(a, b models.FamilyTrade) int { return strings.Compare(a.Time, b.Time) })
	if err := validateTrades(rows, start); err != nil {
		return nil, err
	}
	count := len(rows) - len(x.FamilyTrades)
	x.FamilyTrades = rows
	x.FamilyTradeVersion++
	_, err = f.sess.ID(a.AccountId).Cols("extend").Update(a)
	return count, err
}

func validateTrades(rows []models.FamilyTrade, start int64) error {
	held := map[string]int64{}
	for _, t := range rows {
		at, err := familyTime(familyMinute, t.Time)
		if err != nil || at.Unix() < start || t.Ref == "" || t.Code == "" {
			return errFamilyTrades
		}
		id := t.Product + "/" + t.Code
		q, seen := held[id]
		if (t.Kind != "期初" && t.Cost != nil) || (t.Kind != "买入" && t.Kind != "卖出" && t.Fee != 0) {
			return errFamilyTrades
		}
		switch t.Kind {
		case "期初":
			if seen || t.Units == 0 || t.Time[:10] != time.Unix(start, 0).In(familyZone).Format(time.DateOnly) {
				return errFamilyTrades
			}
			q = t.Units
		case "买入":
			if t.Value == 0 || t.Units == 0 {
				return errFamilyTrades
			}
			q += t.Units
		case "卖出":
			if t.Units == 0 || t.Units > q || t.Value == 0 {
				return errFamilyTrades
			}
			q -= t.Units
		case "估值":
			if q == 0 || t.Units != q {
				return errFamilyTrades
			}
		case "费用", "分红":
			if t.Value == 0 || t.Units != 0 {
				return errFamilyTrades
			}
		default:
			return errFamilyTrades
		}
		if q > 999999999999 {
			return errFamilyTrades
		}
		held[id] = q
	}
	return nil
}
