package services

import (
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"time"
)

// Links and bound sessions use separate hash namespaces from login-based invites.
// A negative ticket identity never represents a family member or a login.
func OpenFamilyGuest(c core.Context, r models.FamilyGuestRequest) (any, error) {
	if len(r.Code) != 26 || len(r.Device) != 64 || (r.Action != "open" && r.Action != "charge" && r.Action != "roster") {
		return nil, errs.ErrParameterInvalid
	}
	var result core.O
	db := datastore.Container.UserDataStore.Choose(0)
	err := db.DoTransaction(c, func(s datastore.DatabaseSession) error {
		now := time.Now().Unix()
		bound := "guest:" + inviteHash(r.Code+":"+r.Device)
		var t models.FamilyTicket
		found, e := s.Where("hash=? AND uid<0 AND until>?", bound, now).Get(&t)
		if e != nil {
			return e
		}
		if !found {
			if r.Action != "open" {
				return errFamilyDenied
			}
			link := "link:" + inviteHash(r.Code)
			ok, e := s.Where("hash=? AND uid=0 AND until>?", link, now).Get(&t)
			if e != nil {
				return e
			}
			if !ok {
				return errFamilyDenied
			}
			t.Uid = -t.Id
			t.Hash = bound
			t.Until = now + 30*86400
			n, e := s.ID(t.Id).Where("uid=0 AND hash=? AND until>?", link, now).Cols("uid", "hash", "until").Update(&t)
			if e != nil {
				return e
			}
			if n != 1 {
				return errFamilyDenied
			}
		}
		if t.Uid != -t.Id || t.Id <= 0 {
			return errFamilyDenied
		}
		if r.Action == "charge" || r.Action == "roster" {
			f := FamilySession{ctx: c, db: db, sess: s, uid: t.Uid}
			_, e := f.Tools(models.FamilyToolsRequest{Action: r.Action, People: r.People, Id: t.Activity, Revision: r.Revision, Charge: r.Charge})
			if e != nil {
				return e
			}
		}
		var a models.FamilyActivity
		ok, e := s.ID(t.Activity).Get(&a)
		if e != nil {
			return e
		}
		if !ok || (!found && a.State != "记录") {
			return errFamilyDenied
		}
		result = core.O{"activity": a, "party": t.Party, "organizer": false, "alias": t.Alias}
		return nil
	})
	return result, err
}
