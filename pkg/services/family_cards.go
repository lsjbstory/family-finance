package services

import (
	"net/http"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
)

var errFamilyPlan = errs.NewNormalError(errs.NormalSubcategoryUser, 40, http.StatusBadRequest, "check installment allocation and posted fees")

func (f *FamilySession) Schedule(r models.FamilyScheduleRequest) (any, error) {
	if f.me.Scope != "all" || f.me.ReadOnly {
		return nil, errFamilyDenied
	}
	card, err := f.account(r.AccountId)
	if err != nil {
		return nil, err
	}
	if card.FamilyType != "credit" || card.Hidden {
		return nil, errFamilyPlan
	}
	if card.Extend == nil {
		card.Extend = &models.AccountExtend{}
	}
	x := card.Extend
	if r.Revision != x.FamilyScheduleVersion {
		return nil, errFamilyConflict
	}
	if x.FamilySchedules == nil {
		x.FamilySchedules = make(map[string][]models.FamilyInstallment)
	}
	if len(r.Lines) == 0 {
		if len(x.FamilySchedules[r.Source]) == 0 {
			return nil, errFamilyPlan
		}
		delete(x.FamilySchedules, r.Source)
	} else {
		x.FamilySchedules[r.Source] = r.Lines
	}
	x.FamilyScheduleVersion++
	_, err = f.sess.ID(card.AccountId).Cols("extend").Update(card)
	return true, err
}

// Recheck after edits, refunds and deletions as well as schedule changes.
// Plans allocate existing principal; only posted fees change the ledger.
func (f *FamilySession) checkCardSchedules() error {
	var cards []models.Account
	if err := f.sess.Where("uid=? AND deleted=? AND family_type=?", f.me.FamilyId, false, "credit").Find(&cards); err != nil {
		return err
	}
	for _, card := range cards {
		if card.Extend == nil || card.Extend.FamilyScheduleVersion == 0 {
			continue
		}
		var entries []models.Transaction
		if err := f.sess.Where("uid=? AND deleted=? AND (account_id=? OR related_account_id=?) AND type<>?", f.me.FamilyId, false, card.AccountId, card.AccountId, models.TRANSACTION_DB_TYPE_TRANSFER_IN).Find(&entries); err != nil {
			return err
		}
		if err := validateFamilyPlans(card, entries); err != nil {
			return err
		}
	}
	return nil
}

func validateFamilyPlans(card models.Account, entries []models.Transaction) error {
	plans := card.Extend.FamilySchedules
	remaining := map[string]int64{}
	first := map[string]string{}
	ordinary := map[string]int64{}
	otherDue := map[string]int64{}
	addDefault := func(key, bill string, principal int64, count int) {
		if count == 0 || len(plans[key]) != 0 {
			return
		}
		start, _ := time.Parse("2006-01", bill)
		for i := 0; i < count; i++ {
			due := principal / int64(count)
			if i == count-1 {
				due += principal % int64(count)
			}
			otherDue[start.AddDate(0, i, 0).Format("2006-01")] += due
		}
	}
	paid := map[string]int64{}
	charges := map[string]int64{}
	if op := card.Extend.FamilyPlan; op != nil {
		remaining["opening"] = op.Principal
		first["opening"] = op.Bill
		addDefault("opening", op.Bill, op.Principal, op.Periods)
	}
	for i, op := range card.Extend.FamilyPlans {
		key := "opening" + idText(int64(i+2))
		remaining[key], first[key] = op.Principal, op.Bill
		addDefault(key, op.Bill, op.Principal, op.Periods)
	}
	for _, e := range entries {
		d := e.FamilyDetails
		if d == nil {
			d = &models.FamilyDetails{}
		}
		if e.Type == models.TRANSACTION_DB_TYPE_TRANSFER_OUT && e.RelatedAccountId == card.AccountId {
			paid[d.Bill] += e.Amount
			continue
		}
		if e.Type != models.TRANSACTION_DB_TYPE_EXPENSE {
			continue
		}
		when := time.UnixMilli(e.TransactionTime).In(familyZone)
		month := d.Bill
		if month == "" {
			if when.Day() > card.FamilyBillDay {
				when = when.AddDate(0, 1, 1-when.Day())
			}
			month = when.Format("2006-01")
		}
		if d.FeeFor != "" {
			if charges[d.FeeFor] != 0 || d.Bill == "" {
				return errFamilyPlan
			}
			charges[d.FeeFor] = e.Amount
			otherDue[month] += e.Amount
			continue
		}
		key := idText(e.TransactionId)
		if d.Periods > 0 || len(plans[key]) != 0 {
			if e.Amount <= 0 || e.FamilyBatch != 0 {
				return errFamilyPlan
			}
			remaining[key] = e.Amount
			addDefault(key, month, e.Amount, d.Periods)
			first[key] = when.Format("2006-01")
		} else {
			ordinary[month] += e.Amount
		}
	}
	unallocated := map[string]int64{}
	for _, rows := range plans {
		for _, row := range rows {
			otherDue[row.Month] += row.Principal
		}
	}
	for k, v := range paid {
		unallocated[k] = v
	}
	for key, lines := range plans {
		var total int64
		last := ""
		for i, row := range lines {
			if date, err := time.Parse("2006-01", row.Month); err != nil || date.Year() < 1970 || row.Month <= last {
				return errFamilyPlan
			}
			total += row.Principal
			last = row.Month
			chargeKey := key + "/" + row.Month
			fee := charges[chargeKey]
			if fee != 0 && (row.Fee == nil || fee != *row.Fee) {
				return errFamilyPlan
			}
			delete(charges, chargeKey)
			if row.Paid > row.Principal+fee || row.Paid > unallocated[row.Month] {
				return errFamilyPlan
			}
			unallocated[row.Month] -= row.Paid
			if i == 0 && row.Month < first[key] {
				return errFamilyPlan
			}
		}
		if total > models.MaximumTransactionAmount {
			return errFamilyPlan
		}
		if month, err := time.Parse("2006-01", key); err == nil {
			now := time.Now().In(familyZone)
			lastDay := month.AddDate(0, 1, -1).Day()
			unissued := key > now.Format("2006-01") || (key == now.Format("2006-01") && now.Day() < min(card.FamilyBillDay, lastDay))
			if unissued || lines[0].Month <= key || total > ordinary[key] || total+paid[key] > ordinary[key]+otherDue[key] {
				return errFamilyPlan
			}
		} else if total != remaining[key] {
			return errFamilyPlan
		}
	}
	if len(charges) != 0 {
		return errFamilyPlan
	}
	return nil
}
