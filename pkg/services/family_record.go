package services

import (
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
	"strconv"
)

func (f *FamilySession) SaveRecord(r models.FamilyRecordRequest) (any, error) {
	if f.me.FamilyId == 0 || f.me.Scope != "all" || f.me.ReadOnly {
		return nil, errFamilyDenied
	}
	d := r.Data
	if (d.End != "" && d.End < d.Start) || (d.Stop != "" && d.Stop < d.Start) {
		return nil, errs.ErrParameterInvalid
	}
	if d.Kind == "保单" {
		id, _ := strconv.ParseInt(d.Member, 10, 64)
		if _, err := f.member(id); err != nil {
			return nil, err
		}
	} else {
		id, _ := strconv.ParseInt(d.Account, 10, 64)
		a, err := f.account(id)
		if err != nil {
			return nil, err
		}
		switch d.Kind {
		case "贷款", "授信":
			if a.FamilyType != "loan" || d.Amount == 0 {
				return nil, errs.ErrParameterInvalid
			}
		case "对账":
			if a.FamilyType != "credit" && a.FamilyType != "bank" {
				return nil, errs.ErrParameterInvalid
			}
		default:
			if a.FamilyType != "securities" {
				return nil, errs.ErrParameterInvalid
			}
		}
	}
	if d.Card != "" {
		id, _ := strconv.ParseInt(d.Card, 10, 64)
		if _, err := f.account(id); err != nil {
			return nil, err
		}
	}
	if d.Parent != "" {
		var p models.FamilyRecord
		ok, err := f.sess.Where("family_id=? AND id=?", f.me.FamilyId, d.Parent).Get(&p)
		if err != nil {
			return nil, err
		}
		if !ok || d.Kind != "贷款" || p.Data.Kind != "授信" || d.Start < p.Data.Start || (p.Data.End != "" && d.Start > p.Data.End) || d.Amount > p.Data.Amount {
			return nil, errs.ErrParameterInvalid
		}
	}
	seen := map[string]bool{}
	for _, line := range d.Lines {
		if line.Entry == "" {
			continue
		}
		if seen[line.Entry] {
			return nil, errs.ErrParameterInvalid
		}
		seen[line.Entry] = true
		var t models.Transaction
		ok, err := f.sess.Where("uid=? AND transaction_id=? AND deleted=?", f.me.FamilyId, line.Entry, false).Get(&t)
		if err != nil {
			return nil, err
		}
		if !ok || t.Type == models.TRANSACTION_DB_TYPE_TRANSFER_IN {
			return nil, errFamilyDenied
		}
		if d.Account != "" && d.Account != idText(t.AccountId) && d.Account != idText(t.RelatedAccountId) {
			return nil, errs.ErrParameterInvalid
		}
	}
	row := models.FamilyRecord{FamilyId: f.me.FamilyId, Data: d, Id: r.Id, Revision: r.Revision + 1}
	if row.Id == 0 {
		row.Id = uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
		if row.Id <= 0 {
			return nil, errs.ErrSystemIsBusy
		}
		_, err := f.sess.Insert(&row)
		return idText(row.Id), err
	}
	var old models.FamilyRecord
	found, err := f.sess.Where("family_id=? AND id=?", f.me.FamilyId, r.Id).Get(&old)
	if err != nil {
		return nil, err
	}
	if !found || old.Data.Kind != d.Kind {
		return nil, errFamilyDenied
	}
	n, err := f.sess.Where("family_id=? AND id=? AND revision=?", f.me.FamilyId, r.Id, r.Revision).Cols("data", "revision").Update(&row)
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, errFamilyConflict
	}
	return idText(r.Id), nil
}
