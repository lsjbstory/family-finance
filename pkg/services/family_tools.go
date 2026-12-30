package services

import (
	"crypto/rand"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

func (f *FamilySession) Tools(r models.FamilyToolsRequest) (any, error) {
	inventory := f.me.Admin || f.me.Inventory
	aa := f.me.Admin || f.me.Sharing
	if r.Action == "theme" {
		if f.me.MemberId == 0 || r.ThemeColor == "" {
			return nil, errs.ErrParameterInvalid
		}
		f.me.ThemeColor = r.ThemeColor
		_, err := f.sess.ID(f.me.MemberId).Cols("theme_color").Update(&f.me)
		return true, err
	}
	if r.Action == "list" {
		// Never include the private directory in an invitation or activity.
		directory := []core.O{}
		if f.me.MemberId > 0 && (inventory || aa || f.me.Scope != "none") {
			var members []models.FamilyMember
			if err := f.sess.Where("family_id=?", f.me.FamilyId).OrderBy("member_id").Find(&members); err != nil {
				return nil, err
			}
			for _, m := range members {
				directory = append(directory, core.O{"id": idText(m.MemberId), "name": m.Name, "disabled": m.Disabled, "self": m.MemberId == f.me.MemberId})
			}
		}
		items := []models.FamilyStock{}
		if inventory {
			if err := f.sess.Where("family_id=?", f.me.FamilyId).OrderBy("id desc").Find(&items); err != nil {
				return nil, err
			}
			if f.me.Scope != "all" {
				for i := range items {
					items[i].Purchases = nil
				}
			}
		}
		activities := []core.O{}
		var tickets []models.FamilyTicket
		if err := f.sess.Where("uid=?", f.uid).Find(&tickets); err != nil {
			return nil, err
		}
		for _, t := range tickets {
			var a models.FamilyActivity
			found, err := f.sess.ID(t.Activity).Get(&a)
			if err != nil {
				return nil, err
			}
			if !found || (!aa && a.Owner == f.uid) {
				continue
			}
			activities = append(activities, core.O{"favorite": t.Favorite, "activity": a, "party": t.Party, "organizer": a.Owner == f.uid})
		}
		return core.O{"directory": directory, "themeColor": f.me.ThemeColor, "inventory": inventory, "sharing": aa, "finance": f.me.MemberId != 0 && f.me.Scope != "none", "joined": f.me.MemberId != 0, "items": items, "activities": activities}, nil
	}
	if r.Action == "stock" {
		if !inventory {
			return nil, errFamilyDenied
		}
		return f.stock(r)
	}
	if r.Action == "join" {
		var t models.FamilyTicket
		ok, err := f.sess.Where("hash=? AND uid=0 AND until>?", inviteHash(r.Code), time.Now().Unix()).Get(&t)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errFamilyDenied
		}
		var activity models.FamilyActivity
		if found, e := f.sess.ID(t.Activity).Get(&activity); e != nil {
			return nil, e
		} else if !found || activity.State != "记录" {
			return nil, errFamilyConflict
		}
		used, err := f.sess.Where("uid=? AND activity=?", f.uid, t.Activity).Exist(&models.FamilyTicket{})
		if err != nil {
			return nil, err
		}
		if used {
			return nil, errFamilyConflict
		}
		t.Uid = f.uid
		t.Hash = ""
		n, err := f.sess.ID(t.Id).Where("uid=0").Cols("uid", "hash").Update(&t)
		if err != nil {
			return nil, err
		}
		if n != 1 {
			return nil, errFamilyConflict
		}
		return idText(t.Activity), nil
	}
	if r.Action == "create" {
		if !aa {
			return nil, errFamilyDenied
		}
		if strings.TrimSpace(r.Name) == "" || len(r.Parties) < 2 {
			return nil, errs.ErrParameterInvalid
		}
		names := map[string]bool{}
		for _, p := range r.Parties {
			if !validRoster(p.People) || strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Name) != p.Name || names[p.Name] {
				return nil, errs.ErrParameterInvalid
			}
			names[p.Name] = true
		}
		id := uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
		ticket := uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
		if id <= 0 || ticket <= 0 {
			return nil, errs.ErrSystemIsBusy
		}
		a := models.FamilyActivity{Id: id, Owner: f.uid, Name: r.Name, Revision: 1, State: "记录", Parties: r.Parties, Charges: []models.FamilyCharge{}, Lines: []models.FamilySettlementLine{}}
		if _, err := f.sess.Insert(&a); err != nil {
			return nil, err
		}
		_, err := f.sess.Insert(&models.FamilyTicket{Id: ticket, Activity: id, Uid: f.uid, Alias: f.me.Name})
		return idText(id), err
	}
	var t models.FamilyTicket
	ok, err := f.sess.Where("activity=? AND uid=?", r.Id, f.uid).Get(&t)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errFamilyDenied
	}
	var a models.FamilyActivity
	ok, err = f.sess.ID(r.Id).Get(&a)
	if err != nil {
		return nil, err
	}
	owner := a.Owner == f.uid
	if !ok || (owner && !aa) || (!owner && r.Action != "charge" && r.Action != "roster") {
		return nil, errFamilyDenied
	}
	if r.Action == "favorite" {
		_, err := f.sess.ID(t.Id).Where("uid=?", f.uid).Cols("favorite").Update(&models.FamilyTicket{Favorite: r.Favorite})
		return true, err
	}
	if a.Revision != r.Revision || a.State == "已确认" {
		return nil, errFamilyConflict
	}
	switch r.Action {
	case "roster":
		// Only the ticket selects the household. Never take a party index from a client.
		if a.State != "记录" || t.Party < 0 || t.Party >= len(a.Parties) || !validRoster(r.People) {
			return nil, errs.ErrParameterInvalid
		}
		before := a.Parties[t.Party].People
		if len(a.Charges) > 0 && (len(r.People) < len(before) || !slices.Equal(before, r.People[:len(before)])) {
			return nil, errFamilyConflict
		}
		a.Parties[t.Party].People = slices.Clone(r.People)
		a.Revision++
		n, e := f.sess.ID(a.Id).Where("revision=?", r.Revision).Cols("parties", "revision").Update(&a)
		if e != nil {
			return nil, e
		}
		if n != 1 {
			return nil, errFamilyConflict
		}
		return true, nil
	case "invite", "guestInvite":
		if a.State != "记录" || r.Party >= len(a.Parties) || strings.TrimSpace(r.Alias) == "" || len([]rune(r.Alias)) > 32 {
			return nil, errs.ErrParameterInvalid
		}
		code := rand.Text()
		id := uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
		if id <= 0 {
			return nil, errs.ErrSystemIsBusy
		}
		ticket := models.FamilyTicket{Id: id, Activity: a.Id, Party: r.Party, Alias: r.Alias, Hash: inviteHash(code), Until: time.Now().Unix() + 600}
		if r.Action == "guestInvite" {
			ticket.Hash = "link:" + ticket.Hash
		}
		_, err := f.sess.Insert(&ticket)
		return code, err
	case "charge":
		if a.State != "记录" || r.Charge == nil || r.Charge.Date > time.Now().In(familyZone).Format(time.DateOnly) || (r.Index == nil && len(a.Charges) >= 2000) {
			return nil, errs.ErrParameterInvalid
		}
		c := r.Charge
		if err = verifyCharge(c, a.Parties); err != nil {
			return nil, err
		}
		c.Author = t.Alias
		if r.Index != nil {
			if !owner || *r.Index >= len(a.Charges) {
				return nil, errFamilyDenied
			}
			c.Author = a.Charges[*r.Index].Author
			a.Charges[*r.Index] = *c
		} else {
			a.Charges = append(a.Charges, *c)
		}
	case "review":
		if a.State != "记录" || len(a.Charges) == 0 {
			return nil, errs.ErrParameterInvalid
		}
		balance := make([]int64, len(a.Parties))
		for _, c := range a.Charges {
			balance[c.PaidBy] += c.Amount
			for j, v := range c.Shares {
				balance[j] -= v
			}
		}
		for _, l := range r.Lines {
			if l.From == l.To || l.From >= len(balance) || l.To >= len(balance) {
				return nil, errs.ErrParameterInvalid
			}
			balance[l.From] += l.Amount
			balance[l.To] -= l.Amount
		}
		for _, v := range balance {
			if v != 0 {
				return nil, errs.ErrParameterInvalid
			}
		}
		a.Lines = r.Lines
		a.State = "核对"
	case "reopen", "confirm":
		if a.State != "核对" {
			return nil, errs.ErrParameterInvalid
		}
		a.State = "已确认"
		if r.Action == "reopen" {
			a.State = "记录"
			a.Lines = []models.FamilySettlementLine{}
		}
	default:
		return nil, errs.ErrParameterInvalid
	}
	a.Revision++
	n, err := f.sess.ID(a.Id).Where("revision=?", r.Revision).Cols("charges", "lines", "state", "revision").Update(&a)
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, errFamilyConflict
	}
	return true, nil
}

func validRoster(people []string) bool {
	if len(people) == 0 || len(people) > 100 {
		return false
	}
	seen := map[string]bool{}
	for _, p := range people {
		if p == "" || p != strings.TrimSpace(p) || len([]rune(p)) > 32 || strings.ContainsAny(p, "\r\n\t") || seen[p] {
			return false
		}
		seen[p] = true
	}
	return true
}

func verifyCharge(c *models.FamilyCharge, parties []models.FamilyParty) error {
	if c.Amount <= 0 || c.PaidBy < 0 || c.PaidBy >= len(parties) || len(c.Included) != len(parties) || len(c.Shares) != len(parties) || (c.Payer != "" && !slices.Contains(parties[c.PaidBy].People, c.Payer)) {
		return errs.ErrParameterInvalid
	}
	// Validate new amounts against the current roster. Stored charges keep their own snapshot.
	if c.Exact != nil {
		if c.ByPeople || len(c.Exact) != len(parties) {
			return errs.ErrParameterInvalid
		}
		remaining := c.Amount
		for i, row := range c.Exact {
			if !slices.Equal(c.Included[i], parties[i].People) || len(row) != len(parties[i].People) {
				return errs.ErrParameterInvalid
			}
			var subtotal int64
			for _, v := range row {
				if v < 0 || v > remaining {
					return errs.ErrParameterInvalid
				}
				remaining -= v
				subtotal += v
			}
			if subtotal != c.Shares[i] {
				return errs.ErrParameterInvalid
			}
		}
		if remaining != 0 {
			return errs.ErrParameterInvalid
		}
		return nil
	}
	weights := make([]int64, len(parties))
	var total, amount int64
	for i, people := range c.Included {
		for j, p := range people {
			if !slices.Contains(parties[i].People, p) || slices.Contains(people[:j], p) {
				return errs.ErrParameterInvalid
			}
		}
		weights[i] = int64(len(people))
		if !c.ByPeople && weights[i] > 0 {
			weights[i] = 1
		}
		total += weights[i]
		amount += c.Shares[i]
	}
	if total == 0 || amount != c.Amount {
		return errs.ErrParameterInvalid
	}
	for i, w := range weights {
		share := c.Amount * w
		if c.Shares[i] < share/total || c.Shares[i] > (share+total-1)/total {
			return errs.ErrParameterInvalid
		}
	}
	return nil
}

func (f *FamilySession) stock(r models.FamilyToolsRequest) (any, error) {
	if strings.TrimSpace(r.Name) == "" || r.Unit == "" || r.Place == "" || !slices.Contains([]string{"备用", "在用", "待到货"}, r.State) {
		return nil, errs.ErrParameterInvalid
	}
	var item models.FamilyStock
	if r.Id != 0 {
		ok, err := f.sess.Where("id=? AND family_id=?", r.Id, f.me.FamilyId).Get(&item)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errFamilyDenied
		}
		if item.Revision != r.Revision {
			return nil, errFamilyConflict
		}
	}
	if r.Assignment != nil {
		// Allow historical allocations to survive a login being disabled, but
		// never accept a new link to another household or a disabled member.
		ids := slices.Clone(r.Assignment.Users)
		if len(ids) > 100 {
			return nil, errs.ErrParameterInvalid
		}
		if r.Assignment.Buyer != "" {
			ids = append(ids, r.Assignment.Buyer)
		}
		for i, id := range ids {
			if i < len(r.Assignment.Users) && slices.Contains(ids[:i], id) {
				return nil, errs.ErrParameterInvalid
			}
			num, e := strconv.ParseInt(id, 10, 64)
			if e != nil || num <= 0 || idText(num) != id {
				return nil, errs.ErrParameterInvalid
			}
			m, e := f.member(num)
			if e != nil {
				return nil, e
			}
			if m.Disabled && ((i < len(r.Assignment.Users) && !slices.Contains(item.Assignment.Users, id)) || (i == len(r.Assignment.Users) && item.Assignment.Buyer != id)) {
				return nil, errFamilyDenied
			}
		}
		item.Assignment = *r.Assignment
	}
	if r.Entry != "" && !slices.Contains(item.Purchases, r.Entry) {
		if f.me.Scope != "all" || f.me.ReadOnly {
			return nil, errFamilyDenied
		}
		ok, err := f.sess.Where("uid=? AND deleted=? AND type=? AND transaction_id=?", f.me.FamilyId, false, models.TRANSACTION_DB_TYPE_EXPENSE, r.Entry).Exist(&models.Transaction{})
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errFamilyDenied
		}
		item.Purchases = append(item.Purchases, r.Entry)
	}
	item.Revision++
	item.FamilyId = f.me.FamilyId
	item.Name, item.Alias, item.Place, item.Unit, item.Quantity, item.State, item.Updated = r.Name, r.Alias, r.Place, r.Unit, r.Quantity, r.State, time.Now().In(familyZone).Format(time.DateOnly)
	if r.Id == 0 {
		item.Id = uuid.Container.GenerateUuid(uuid.UUID_TYPE_FAMILY)
		if item.Id <= 0 {
			return nil, errs.ErrSystemIsBusy
		}
		_, err := f.sess.Insert(&item)
		return idText(item.Id), err
	}
	n, err := f.sess.ID(r.Id).Where("revision=?", r.Revision).Cols("assignment", "name", "alias", "quantity", "unit", "place", "state", "updated", "purchases", "revision").Update(&item)
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, errFamilyConflict
	}
	return idText(item.Id), nil
}
