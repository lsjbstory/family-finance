package services

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
)

var errFamilyAsset = errs.NewNormalError(errs.NormalSubcategoryUser, 39, http.StatusBadRequest, "check asset dates, value, funding and loan")

func (f *FamilySession) checkAssetEntry(t *models.Transaction, r models.FamilyEntryRequest) error {
	if t.FamilyDetails != nil && t.FamilyDetails.AssetId != 0 && t.FamilyRefundOf == 0 {
		if err := f.canWrite(t.FamilyDetails.AssetId, 0, time.UnixMilli(t.TransactionTime).Unix()); err != nil {
			return err
		}
	}
	when := time.UnixMilli(t.TransactionTime).In(familyZone)
	for _, id := range []int64{r.AccountId, r.ToId, r.AssetId} {
		if id == 0 {
			continue
		}
		if id == r.AssetId {
			if r.AccountId == id || r.ToId == id {
				return errFamilyAsset
			}
			if err := f.canWrite(id, 0, when.Unix()); err != nil {
				return err
			}
			if r.Effect != "" || r.Kind == "transfer" {
				return errFamilyAsset
			}
		}
		a, err := f.account(id)
		if err != nil {
			return err
		}
		if a.FamilyType != "property" {
			if id == r.AssetId {
				return errFamilyAsset
			}
			continue
		}
		if id != r.AssetId && r.Effect != "value" {
			return errFamilyAsset
		}
		if a.Extend != nil && a.Extend.FamilyAsset != nil {
			asset := a.Extend.FamilyAsset
			at := when.Format(familyMinute)
			if at < asset.Bought || (asset.Sold != "" && (at > asset.Sold || r.Effect == "value")) {
				return errFamilyAsset
			}
		}
	}
	return nil
}

// Link every leg to the asset. A sale may pay the lender directly, so only
// post the actual net settlement to the household's cash account.
func (f *FamilySession) Asset(r models.FamilyAssetRequest) (any, error) {
	if !f.me.Admin {
		return nil, errFamilyDenied
	}
	if r.Id == 0 {
		if r.Action != "buy" || strings.TrimSpace(r.Name) == "" {
			return nil, errFamilyAsset
		}
		when, err := familyTime(familyMinute, r.OccurredAt)
		if err != nil {
			return nil, err
		}
		key, err := f.AddAccount(models.FamilyAccountRequest{FamilyNameRequest: models.FamilyNameRequest{Name: r.Name}, OwnerId: r.OwnerId, AccountType: "property", OpeningDate: when.Format(time.DateOnly)})
		if err != nil {
			return nil, err
		}
		r.Id, err = strconv.ParseInt(key.(string), 10, 64)
		if err != nil {
			return nil, err
		}
	}
	a, err := f.account(r.Id)
	if err != nil {
		return nil, err
	}
	if a.FamilyType != "property" || a.Hidden {
		return nil, errFamilyAsset
	}
	if a.Extend == nil {
		a.Extend = &models.AccountExtend{}
	}
	if a.Extend.FamilyAsset == nil {
		a.Extend.FamilyAsset = &models.FamilyAsset{}
	}
	p := a.Extend.FamilyAsset
	if p.Revision != r.Revision || r.Expected != a.Balance {
		return nil, errFamilyConflict
	}
	if r.Action == "undo" {
		if p.Sold == "" {
			return nil, errFamilyAsset
		}
		sold, err := familyTime(familyMinute, p.Sold)
		if err != nil {
			return nil, err
		}
		var rows []models.Transaction
		if err = f.sess.Where("uid=? AND deleted=? AND type<>? AND transaction_time>=?", f.me.FamilyId, false, models.TRANSACTION_DB_TYPE_TRANSFER_IN, sold.UnixMilli()).OrderBy("transaction_time desc").Find(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			d := row.FamilyDetails
			if d != nil && d.AssetId == r.Id && d.Operation == "sell" {
				if err = Transactions.deleteTransaction(f.ctx, f.sess, f.me.FamilyId, row.TransactionId); err != nil {
					return nil, err
				}
			}
		}
		p.Sold, p.Method, p.Proceeds, p.Repaid, p.Fee, p.Fees = "", "", 0, 0, 0, nil
	} else {
		if p.Sold != "" {
			return nil, errFamilyAsset
		}
		if r.Action == "sell" {
			r.LoanId = p.LoanId
		}
		if r.LoanId != 0 {
			loan, err := f.account(r.LoanId)
			if err != nil {
				return nil, err
			}
			if loan.FamilyType != "loan" || (r.Action == "sell" && r.Principal > -loan.Balance) {
				return nil, errFamilyAsset
			}
		} else if r.Principal > 0 {
			return nil, errFamilyAsset
		}
		if r.Action == "profile" {
			if p.Bought != "" {
				return nil, errFamilyAsset
			}
			p.Price, p.LoanId = r.Price, r.LoanId
		} else if err = f.assetSettlement(a, r); err != nil {
			return nil, err
		}
	}
	p.Revision++
	_, err = f.sess.ID(a.AccountId).Cols("extend", "family_cost").Update(a)
	return idText(r.Id), err
}

func (f *FamilySession) assetSettlement(a *models.Account, r models.FamilyAssetRequest) error {
	p := a.Extend.FamilyAsset
	when, err := familyTime(familyMinute, r.OccurredAt)
	if err != nil {
		return err
	}
	if err = f.canWrite(r.Id, 0, when.Unix()); err != nil {
		return err
	}
	if r.BankId != 0 {
		bank, err := f.account(r.BankId)
		if err != nil {
			return err
		}
		if bank.FamilyType != "" && bank.FamilyType != "cash" && bank.FamilyType != "bank" && bank.FamilyType != "wallet" {
			return errFamilyAsset
		}
	}
	var fees int64
	for _, fee := range r.Fees {
		fees += fee.Amount
	}
	if fees > models.MaximumTransactionAmount {
		return errFamilyAsset
	}
	post := func(from, to, amount int64, category string) error {
		if amount == 0 && !(from == r.Id && to == 0) {
			return nil
		}
		if from == 0 || amount > models.MaximumTransactionAmount || amount < models.MinimumTransactionAmount {
			return errFamilyAsset
		}
		if err := f.canWrite(from, to, when.Unix()); err != nil {
			return err
		}
		d := &models.FamilyDetails{AssetId: r.Id, Operation: r.Action}
		t := models.Transaction{Type: models.TRANSACTION_DB_TYPE_EXPENSE, Amount: amount, AccountId: from, FamilyDetails: d}
		if to != 0 {
			t.Type, t.RelatedAccountId, t.RelatedAccountAmount = models.TRANSACTION_DB_TYPE_TRANSFER_OUT, to, amount
		} else if from == r.Id {
			t.Type, d.Effect = models.TRANSACTION_DB_TYPE_INCOME, "value"
		}
		id, err := f.category(t.Type, category)
		if err != nil {
			return err
		}
		t.CategoryId = id
		return f.post(&t, when.Unix())
	}
	if r.Action == "buy" {
		used, err := f.sess.Where("uid=? AND account_id=? AND type<>? AND deleted=?", f.me.FamilyId, r.Id, models.TRANSACTION_DB_TYPE_MODIFY_BALANCE, false).Exist(&models.Transaction{})
		if err != nil {
			return err
		}
		if used {
			return errFamilyAsset
		}
	}
	var other, extraLoans int64
	usedAccounts := map[int64]bool{r.LoanId: true, r.BankId: true}
	for _, leg := range r.Other {
		if usedAccounts[leg.AccountId] {
			return errFamilyAsset
		}
		usedAccounts[leg.AccountId] = true
		account, err := f.account(leg.AccountId)
		if err != nil {
			return err
		}
		if account.Hidden {
			return errFamilyAsset
		}
		title := "购置自付"
		switch account.FamilyType {
		case "loan":
			if r.Action == "buy" {
				p.AdditionalLoans = append(p.AdditionalLoans, idText(leg.AccountId))
				title = "贷款直付"
			} else {
				if !slices.Contains(p.AdditionalLoans, idText(leg.AccountId)) || leg.Amount > -account.Balance {
					return errFamilyAsset
				}
				title = "处置代还本金"
			}
			extraLoans += leg.Amount
		case "cash", "bank", "wallet", "":
			if r.Action == "sell" {
				title = "处置实收"
			}
		case "receivable":
			if r.Action != "sell" {
				return errFamilyAsset
			}
			title = "处置待收款"
		default:
			return errFamilyAsset
		}
		other += leg.Amount
		if other+r.Principal > r.Price {
			return errFamilyAsset
		}
		if r.Action == "buy" {
			err = post(leg.AccountId, r.Id, leg.Amount, title)
		} else {
			err = post(r.Id, leg.AccountId, leg.Amount, title)
		}
		if err != nil {
			return err
		}
	}
	if r.Action == "buy" {
		if p.Bought != "" || a.Balance != 0 || r.Price <= 0 || r.Principal > r.Price || r.Price+fees > models.MaximumTransactionAmount {
			return errFamilyAsset
		}
		if err = post(r.BankId, r.Id, r.Price-r.Principal-other, "购置自付"); err != nil {
			return err
		}
		if err = post(r.LoanId, r.Id, r.Principal, "贷款直付"); err != nil {
			return err
		}
		for _, fee := range r.Fees {
			if err = post(r.BankId, 0, fee.Amount, fee.Name); err != nil {
				return err
			}
		}
		p.Price, p.Bought, p.LoanId, p.Borrowed = r.Price, r.OccurredAt, r.LoanId, r.Principal+extraLoans
		a.FamilyCost = r.Price + fees
		return nil
	}
	if r.OccurredAt < p.Bought || r.Method == "" || (r.Method == "赠与" && r.Price != 0) {
		return errFamilyAsset
	}
	var later []models.Transaction
	if err = f.sess.Where("uid=? AND deleted=? AND transaction_time>=?", f.me.FamilyId, false, when.Add(time.Minute).UnixMilli()).Find(&later); err != nil {
		return err
	}
	for _, t := range later {
		if t.AccountId == r.Id || (t.FamilyDetails != nil && t.FamilyDetails.AssetId == r.Id) || (r.Principal > 0 && t.AccountId == r.LoanId) || (extraLoans > 0 && slices.Contains(p.AdditionalLoans, idText(t.AccountId))) {
			return errFamilyAsset
		}
	}
	received := r.Price - fees - r.Principal - other
	if err = post(r.Id, 0, r.Price-fees-a.Balance, "处置损益"); err != nil {
		return err
	}
	if err = post(r.Id, r.LoanId, r.Principal, "处置代还本金"); err != nil {
		return err
	}
	if received >= 0 {
		err = post(r.Id, r.BankId, received, "处置实收")
	} else {
		err = post(r.BankId, r.Id, -received, "处置补付")
	}
	if err != nil {
		return err
	}
	p.Sold, p.Method, p.Proceeds, p.Fee, p.Repaid = r.OccurredAt, r.Method, r.Price, fees, r.Principal+extraLoans
	p.Fees = r.Fees
	return nil
}
