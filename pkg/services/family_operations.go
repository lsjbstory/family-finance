package services

import (
	"net/http"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

var errFamilyConflict = errs.NewNormalError(errs.NormalSubcategoryUser, 37, http.StatusConflict, "family entry has changed")
var errFamilyRefund = errs.NewNormalError(errs.NormalSubcategoryUser, 38, http.StatusBadRequest, "check original expense and refunds")

func (f *FamilySession) applyDetails(t *models.Transaction, r models.FamilyEntryRequest) error {
	if r.Broker != nil {
		return errs.ErrParameterInvalid
	}
	if r.FeeFor != "" && (r.Kind != "expense" || r.Bill == "" || r.Periods != 0 || r.Effect != "" || t.FamilyBatch != 0) {
		return errs.ErrParameterInvalid
	}
	if t.TransactionId != 0 {
		effect := ""
		if t.FamilyDetails != nil {
			effect = t.FamilyDetails.Effect
		}
		if effect != r.Effect || t.FamilyRefundOf != r.RefundOf {
			return errs.ErrParameterInvalid
		}
	}
	if (r.Effect == "refund") != (r.RefundOf != 0) || (r.Effect == "claim") != (r.Year != 0) || (r.Effect != "profit" && r.Effect != "value" && r.Amount <= 0) {
		return errs.ErrParameterInvalid
	}
	if r.Effect != "" && (r.Periods != 0 || r.Bill != "" || (r.Effect == "refund" && r.Kind != "expense") || (r.Effect != "refund" && r.Kind != "income")) {
		return errs.ErrParameterInvalid
	}
	if r.Periods != 0 || r.Bill != "" {
		id := r.AccountId
		if r.Kind == "transfer" {
			id = r.ToId
		}
		a, err := f.account(id)
		if err != nil {
			return err
		}
		if a.FamilyType != "credit" || r.Kind == "income" || (r.Periods > 0 && (r.Kind != "expense" || r.Periods < 2 || int64(r.Periods) > r.Amount)) {
			return errs.ErrParameterInvalid
		}
		if r.FeeFor != "" && (a.Extend == nil || len(a.Extend.FamilySchedules) == 0 || !strings.HasSuffix(r.FeeFor, "/"+r.Bill)) {
			return errFamilyPlan
		}
		if r.Bill != "" {
			date, err := time.Parse("2006-01", r.Bill)
			if err != nil || date.Year() < 1970 {
				return errs.ErrDateRangeInvalid
			}
		}
	}
	if r.Effect == "claim" && r.Year > time.UnixMilli(t.TransactionTime).In(familyZone).Year() {
		return errs.ErrDateRangeInvalid
	}
	if r.Effect == "profit" || r.Effect == "value" {
		a, err := f.account(r.AccountId)
		if err != nil {
			return err
		}
		if (r.Effect == "profit" && a.FamilyType != "securities" && a.FamilyType != "fund" && a.FamilyType != "fixed") || (r.Effect == "value" && a.FamilyType != "property") {
			return errs.ErrParameterInvalid
		}
		if r.Verified == nil || (len(r.Holdings) > 0 && a.FamilyType != "securities") {
			return errs.ErrParameterInvalid
		}
		var sum int64
		for _, amount := range r.Holdings {
			sum += amount
		}
		if sum > *r.Verified {
			return errs.ErrParameterInvalid
		}
		if err := f.checkFamilyBalance(r.AccountId, t.TransactionTime, t.TransactionId, r.Amount, *r.Verified); err != nil {
			return err
		}
	} else if len(r.Holdings) > 0 || r.Verified != nil {
		return errs.ErrParameterInvalid
	}
	t.FamilyDetails = &r.FamilyDetails
	if r.Effect == "refund" {
		original, err := f.editableEntry(r.RefundOf)
		if err != nil {
			return err
		}
		if original.Type != models.TRANSACTION_DB_TYPE_EXPENSE || original.FamilyRefundOf != 0 || original.FamilyBatch != 0 || earlierMinute(t, original) {
			return errFamilyRefund
		}
		t.Amount, t.CategoryId, t.FamilyRefundOf, t.BeneficiaryId = -r.Amount, original.CategoryId, r.RefundOf, original.BeneficiaryId
		if original.FamilyDetails != nil {
			t.FamilyDetails.AssetId = original.FamilyDetails.AssetId
		}
		original.Amount -= r.Amount
		if original.Amount < 0 {
			return errFamilyRefund
		}
		return f.checkRefunds(original, false, t.TransactionId)
	}
	if err := f.checkRefunds(t, false); err != nil {
		return err
	}
	if r.CategoryId > 0 {
		if f.me.Scope != "all" && t.CategoryId != r.CategoryId {
			return errFamilyDenied
		}
		t.CategoryId = r.CategoryId
		return nil
	}
	id, err := f.category(t.Type, r.Category)
	t.CategoryId = id
	return err
}

func earlierMinute(a, b *models.Transaction) bool {
	return a.TransactionTime/60000 < b.TransactionTime/60000
}

// Check both the source and all existing linked refunds in the same write transaction.
func (f *FamilySession) checkRefunds(t *models.Transaction, removing bool, exclude ...int64) error {
	if t.Type != models.TRANSACTION_DB_TYPE_EXPENSE || t.TransactionId == 0 || t.FamilyRefundOf != 0 {
		return nil
	}
	var rows []models.Transaction
	err := f.sess.Where("uid=? AND deleted=? AND family_refund_of=?", f.me.FamilyId, false, t.TransactionId).Find(&rows)
	if err != nil {
		return err
	}
	remaining := t.Amount
	for _, r := range rows {
		if len(exclude) > 0 && exclude[0] == r.TransactionId {
			continue
		}
		if err := f.canWrite(r.AccountId, 0, utils.GetUnixTimeFromTransactionTime(r.TransactionTime)); err != nil {
			return err
		}
		remaining += r.Amount
		if removing || remaining < 0 || earlierMinute(&r, t) || (t.FamilyBatch != 0 && r.AccountId != t.AccountId) {
			return errFamilyRefund
		}
	}
	return nil
}

// A split purchase, one repayment with interest, or one receipt with an advance
// recovery has one total. All legs succeed together and share the same minute.
func (f *FamilySession) Batch(req models.FamilyBatchRequest) (any, error) {
	return f.batch(req, nil)
}

func (f *FamilySession) batch(req models.FamilyBatchRequest, posting *models.FamilyPosting) (any, error) {
	first := req.Entries[0]
	split := first.Kind == "expense"
	if !split && (first.Kind != "transfer" || len(req.Entries) != 2) {
		return nil, errs.ErrParameterInvalid
	}
	var sum int64
	var batch int64
	accounts := make(map[int64]bool)
	edited := make(map[int64]bool)
	for i, r := range req.Entries {
		if (first.Id == 0 && r.Id != 0) || (!split && first.Id != 0 && r.Id == 0) || r.OccurredAt == "" || r.OccurredAt != first.OccurredAt || r.Effect != "" || r.Periods != 0 || r.Bill != "" || r.Amount <= 0 {
			return nil, errs.ErrParameterInvalid
		}
		if split {
			if r.Kind != "expense" || accounts[r.AccountId] || r.AssetId != first.AssetId || r.Category != first.Category || r.CategoryId != first.CategoryId || r.BeneficiaryId != first.BeneficiaryId || r.Comment != first.Comment {
				return nil, errs.ErrParameterInvalid
			}
			accounts[r.AccountId] = true
		} else if i == 1 && !((r.Kind == "expense" && r.AccountId == first.AccountId) || (r.Kind == "income" && r.AccountId == first.ToId)) {
			return nil, errs.ErrParameterInvalid
		}
		sum += r.Amount
	}
	if sum != req.Total || (len(req.Removed) > 0 && (!split || first.Id == 0 || !f.me.Admin)) {
		return nil, errs.ErrParameterInvalid
	}
	if first.Id == 0 {
		batch = uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
		if batch <= 0 {
			return nil, errs.ErrSystemIsBusy
		}
	}
	for i, r := range req.Entries {
		t := &models.Transaction{FamilyBatch: batch}
		if r.Id != 0 {
			old, err := f.editableEntry(r.Id)
			if err != nil {
				return nil, err
			}
			if i == 0 {
				batch = old.FamilyBatch
			}
			if batch == 0 || old.FamilyBatch != batch || edited[r.Id] {
				return nil, errFamilyDenied
			}
			if old.FamilyRevision != r.Revision {
				return nil, errFamilyConflict
			}
			edited[r.Id] = true
			t = old
		}
		if err := f.fillEntry(t, r.FamilyEntryRequest); err != nil {
			return nil, err
		}
		if r.Id == 0 {
			if err := f.post(t, utils.GetUnixTimeFromTransactionTime(t.TransactionTime)); err != nil {
				return nil, err
			}
			if err := f.replaceTags(t, r.TagIds); err != nil {
				return nil, err
			}
			if err := f.replacePictures(t, r.PictureIds); err != nil {
				return nil, err
			}
			if posting != nil {
				posting.Entries = append(posting.Entries, idText(t.TransactionId))
			}
		} else if _, err := f.updateEntry(t); err != nil {
			return nil, err
		}
	}
	for _, r := range req.Removed {
		t, err := f.editableEntry(r.Id)
		if err != nil {
			return nil, err
		}
		if edited[r.Id] || t.FamilyBatch != batch || t.Type != models.TRANSACTION_DB_TYPE_EXPENSE || t.FamilyRefundOf != 0 {
			return nil, errFamilyDenied
		}
		if t.FamilyRevision != *r.Revision {
			return nil, errFamilyConflict
		}
		if err = f.checkRefunds(t, true); err != nil {
			return nil, err
		}
		if err = Transactions.deleteTransaction(f.ctx, f.sess, f.me.FamilyId, t.TransactionId); err != nil {
			return nil, err
		}
	}
	if first.Id != 0 {
		count, err := f.sess.Where("uid=? AND deleted=? AND family_batch=? AND type<>?", f.me.FamilyId, false, batch, models.TRANSACTION_DB_TYPE_TRANSFER_IN).Count(&models.Transaction{})
		if err != nil {
			return nil, err
		}
		if count != int64(len(req.Entries)) {
			return nil, errFamilyDenied
		}
	}
	return idText(batch), nil
}

func (f *FamilySession) Remove(req models.FamilyRemoveRequest) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	t, err := f.editableEntry(req.Id)
	if err != nil {
		return nil, err
	}
	if t.FamilyRevision != *req.Revision {
		return nil, errFamilyConflict
	}
	if err = f.checkRefunds(t, true); err != nil {
		return nil, err
	}
	rows := []models.Transaction{*t}
	if t.FamilyBatch != 0 {
		rows = nil
		if err = f.sess.Where("uid=? AND deleted=? AND family_batch=? AND type<>?", f.me.FamilyId, false, t.FamilyBatch, models.TRANSACTION_DB_TYPE_TRANSFER_IN).Find(&rows); err != nil {
			return nil, err
		}
	}
	for _, row := range rows {
		if err = f.checkRefunds(&row, true); err != nil {
			return nil, err
		}
		if err = Transactions.deleteTransaction(f.ctx, f.sess, f.me.FamilyId, row.TransactionId); err != nil {
			return nil, err
		}
	}
	return true, nil
}

func (f *FamilySession) SplitRefund(r models.FamilySplitRefundRequest) (any, error) {
	if f.me.Scope != "all" {
		return nil, errFamilyDenied
	}
	original, err := f.editableEntry(r.Id)
	if err != nil {
		return nil, err
	}
	if original.FamilyBatch == 0 || original.FamilyRefundOf != 0 {
		return nil, errFamilyRefund
	}
	when, err := familyTime(familyMinute, r.OccurredAt)
	if err != nil {
		return nil, err
	}
	var rows []models.Transaction
	if err = f.sess.Where("uid=? AND deleted=? AND family_batch=?", f.me.FamilyId, false, original.FamilyBatch).Find(&rows); err != nil {
		return nil, err
	}
	batch := uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
	if batch <= 0 {
		return nil, errs.ErrSystemIsBusy
	}
	var total int64
	for _, p := range rows {
		if p.Type != models.TRANSACTION_DB_TYPE_EXPENSE || p.FamilyRefundOf != 0 || p.TransactionTime/60000 > when.Unix()/60 {
			return nil, errFamilyRefund
		}
		if p.FamilyRevision != r.Revision {
			return nil, errFamilyConflict
		}
		amount, ok := r.Amounts[idText(p.TransactionId)]
		if !ok {
			continue
		}
		delete(r.Amounts, idText(p.TransactionId))
		if amount == 0 {
			continue
		}
		total += amount
		p.Amount -= amount
		if p.Amount < 0 {
			return nil, errFamilyRefund
		}
		if err = f.checkRefunds(&p, false); err != nil {
			return nil, err
		}
		t := models.Transaction{Type: p.Type, AccountId: p.AccountId, Amount: -amount, CategoryId: p.CategoryId, BeneficiaryId: p.BeneficiaryId,
			FamilyBatch: batch, FamilyRefundOf: p.TransactionId, FamilyDetails: &models.FamilyDetails{Effect: "refund"}}
		if p.FamilyDetails != nil {
			t.FamilyDetails.AssetId = p.FamilyDetails.AssetId
		}
		if err = f.post(&t, when.Unix()); err != nil {
			return nil, err
		}
	}
	if len(r.Amounts) > 0 || total != r.Total {
		return nil, errFamilyRefund
	}
	return idText(batch), nil
}
