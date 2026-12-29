package services

import (
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

func (f *FamilySession) SplitBook(r models.FamilySplitRequest) (any, error) {
	if f.me.Scope != "all" || f.me.ReadOnly || f.me.FamilyId == 0 || (!f.me.Sharing && !f.me.Admin) {
		return nil, errFamilyDenied
	}
	if r.Id != 0 {
		return f.settle(r)
	}
	s := models.FamilySplitBook{FamilyId: f.me.FamilyId, Receivable: r.Receivable, Payable: r.Payable, Revision: 1}
	type cost struct {
		date, name  string
		paid, share int64
	}
	var costs []cost
	if r.Activity != 0 {
		var ticket models.FamilyTicket
		ok, err := f.sess.Where("uid=? AND activity=?", f.uid, r.Activity).Get(&ticket)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errFamilyDenied
		}
		var a models.FamilyActivity
		ok, err = f.sess.ID(r.Activity).Get(&a)
		if err != nil {
			return nil, err
		}
		if !ok || a.State != "已确认" || r.Revision != a.Revision {
			return nil, errFamilyConflict
		}
		s.Name = a.Name
		s.Source = idText(a.Id)
		for _, c := range a.Charges {
			part := cost{date: c.Date, name: c.Name, share: c.Shares[ticket.Party]}
			if c.PaidBy == ticket.Party {
				part.paid = c.Amount
			}
			if part.paid+part.share > 0 {
				costs = append(costs, part)
			}
		}
		for _, l := range a.Lines {
			if l.From == ticket.Party {
				s.Lines = append(s.Lines, models.FamilyDue{Contact: a.Parties[l.To].Name, Amount: l.Amount})
			}
			if l.To == ticket.Party {
				s.Lines = append(s.Lines, models.FamilyDue{Contact: a.Parties[l.From].Name, Amount: l.Amount, Receive: true})
			}
		}
	} else {
		// Old manual settlements remain payable, but new ones require a confirmed activity.
		return nil, errs.ErrParameterInvalid
	}
	var old models.FamilySplitBook
	exists, err := f.sess.Where("family_id=? AND source=?", s.FamilyId, s.Source).Get(&old)
	if err != nil {
		return nil, err
	}
	if exists {
		return idText(old.Id), nil
	}
	var net, owed int64
	for _, l := range s.Lines {
		if l.Settled != 0 {
			return nil, errs.ErrParameterInvalid
		}
		if l.Receive {
			net -= l.Amount
		} else {
			net += l.Amount
			owed += l.Amount
		}
	}
	accounts := map[int64]string{s.Receivable: "receivable"}
	if owed > 0 {
		if s.Payable == s.Receivable {
			return nil, errs.ErrParameterInvalid
		}
		accounts[s.Payable] = "payable"
	} else {
		s.Payable = 0
	}
	for id, kind := range accounts {
		a, e := f.account(id)
		if e != nil {
			return nil, e
		}
		if a.FamilyType != kind || a.Hidden {
			return nil, errs.ErrParameterInvalid
		}
	}
	used := 0
	for _, c := range costs {
		s.Share += c.share
		net += c.paid - c.share
		if c.paid > 0 {
			if used >= len(r.Payments) {
				return nil, errs.ErrParameterInvalid
			}
			p := r.Payments[used]
			if err := f.aaPayment(p, p.Bank, s.Receivable, c.paid, c.date, s.Name, c.name); err != nil {
				return nil, err
			}
			used++
		}
		if c.share > 0 {
			_, err := f.AddEntry(models.FamilyEntryRequest{Kind: "expense", AccountId: s.Receivable, Amount: c.share, OccurredAt: c.date + "T00:00", Category: "共同消费", Comment: c.name, FamilyDetails: models.FamilyDetails{Event: s.Name, Operation: "aa"}})
			if err != nil {
				return nil, err
			}
		}
	}
	if net != 0 || len(costs) == 0 || used != len(r.Payments) {
		return nil, errs.ErrParameterInvalid
	}
	if owed > 0 {
		if err := f.aaPayment(models.FamilyPayment{}, s.Payable, s.Receivable, owed, costs[len(costs)-1].date, s.Name, "确认应付"); err != nil {
			return nil, err
		}
	}
	s.Id = uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
	if s.Id <= 0 {
		return nil, errs.ErrSystemIsBusy
	}
	_, err = f.sess.Insert(&s)
	return idText(s.Id), err
}

func (f *FamilySession) aaPayment(p models.FamilyPayment, from, to, amount int64, date, event, reason string) error {
	if from == 0 || to == 0 || from == to || date == "" {
		return errs.ErrParameterInvalid
	}
	if p.Bank != 0 {
		bank, err := f.account(p.Bank)
		if err != nil {
			return err
		}
		switch bank.FamilyType {
		case "cash", "bank", "wallet", "credit":
		default:
			return errs.ErrParameterInvalid
		}
	}
	d := models.FamilyDetails{Event: event, Operation: "aa"}
	if p.Entry == 0 {
		_, err := f.AddEntry(models.FamilyEntryRequest{Kind: "transfer", AccountId: from, ToId: to, Amount: amount, OccurredAt: date + "T00:00", Category: "家庭转账", Comment: reason, FamilyDetails: d})
		return err
	}
	t, err := f.editableEntry(p.Entry)
	if err != nil {
		return err
	}
	if t.FamilyRevision != p.Revision {
		return errFamilyConflict
	}
	at := time.UnixMilli(t.TransactionTime).In(familyZone)
	if at.Format(time.DateOnly) != date || t.AccountId != from || t.Amount != amount || t.FamilyBatch != 0 || t.FamilyRefundOf != 0 || t.FamilyDetails != nil && (t.FamilyDetails.Effect != "" || t.FamilyDetails.Periods != 0 || t.FamilyDetails.FeeFor != "" || t.FamilyDetails.AssetId != 0) {
		return errs.ErrParameterInvalid
	}
	convert := t.Type == models.TRANSACTION_DB_TYPE_EXPENSE
	if !convert && (t.Type != models.TRANSACTION_DB_TYPE_TRANSFER_OUT || t.RelatedAccountId != to) {
		return errs.ErrParameterInvalid
	}
	if err = f.checkRefunds(t, true); err != nil {
		return err
	}
	if err = f.canWrite(from, to, at.Unix()); err != nil {
		return err
	}
	t.Type = models.TRANSACTION_DB_TYPE_TRANSFER_OUT
	t.CategoryId, err = f.category(t.Type, "家庭转账")
	if err != nil {
		return err
	}
	t.RelatedAccountId, t.RelatedAccountAmount = to, amount
	t.BeneficiaryId = 0
	t.FamilyDetails = &d
	t.UpdatedByMemberId = f.me.MemberId
	t.FamilyRevision++
	return Transactions.modifyTransaction(f.ctx, f.sess, t, convert, 0, nil, nil, nil, nil)
}

func (f *FamilySession) settle(r models.FamilySplitRequest) (any, error) {
	var s models.FamilySplitBook
	ok, err := f.sess.Where("family_id=? AND id=?", f.me.FamilyId, r.Id).Get(&s)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errFamilyDenied
	}
	if s.Revision != r.Revision {
		return nil, errFamilyConflict
	}
	if r.Index >= len(s.Lines) || len(r.Payments) != 1 {
		return nil, errs.ErrParameterInvalid
	}
	l := &s.Lines[r.Index]
	if r.Paid <= 0 || l.Settled+r.Paid > l.Amount {
		return nil, errs.ErrParameterInvalid
	}
	p := r.Payments[0]
	from, to := p.Bank, s.Payable
	if l.Receive {
		from, to = s.Receivable, p.Bank
	}
	if err := f.aaPayment(p, from, to, r.Paid, r.Date, s.Name, l.Contact); err != nil {
		return nil, err
	}
	l.Settled += r.Paid
	s.Revision++
	n, err := f.sess.ID(s.Id).Where("revision=?", r.Revision).Cols("revision", "lines").Update(&s)
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, errFamilyConflict
	}
	return idText(s.Id), nil
}
