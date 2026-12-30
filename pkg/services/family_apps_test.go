package services

import (
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
	"github.com/stretchr/testify/require"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestFamilyApps(t *testing.T) {
	oldDB, oldID := datastore.Container, uuid.Container
	datastore.Container = &datastore.DataStoreContainer{}
	uuid.Container = &uuid.UuidContainer{}
	defer func() { datastore.Container = oldDB; uuid.Container = oldID }()
	cfg := &settings.Config{UuidGeneratorType: settings.InternalUuidGeneratorType, DatabaseConfig: &settings.DatabaseConfig{DatabaseType: settings.Sqlite3DbType, DatabasePath: t.TempDir() + "/fiction.db", MaxOpenConnection: 1}}
	require.NoError(t, uuid.InitializeUuidGenerator(cfg))
	require.NoError(t, datastore.InitializeDataStore(cfg))
	db := datastore.Container.UserDataStore.Choose(0)
	require.NoError(t, db.SyncStructs(new(models.FamilyMember), new(models.Account), new(models.TransactionCategory), new(models.Transaction), new(models.FamilyTicket), new(models.FamilyActivity), new(models.FamilySplitBook), new(models.FamilyStock)))
	uid := int64(1)
	require.NoError(t, db.DoTransaction(nil, func(s datastore.DatabaseSession) error {
		_, e := s.Insert(&models.FamilyMember{MemberId: 1, FamilyId: 1, Uid: &uid, Name: "甲", Admin: true, Scope: "all"})
		return e
	}))
	type Req = models.FamilyToolsRequest
	act := func(user int64, r Req, fail bool) any {
		t.Helper()
		v, e := WithFamily(nil, user, r, (*FamilySession).Tools)
		if fail {
			require.Error(t, e)
		} else {
			require.NoError(t, e)
		}
		return v
	}
	id := func(v any) int64 { n, e := strconv.ParseInt(v.(string), 10, 64); require.NoError(t, e); return n }
	stock := Req{Action: "stock", Name: "测试纸巾", Quantity: 3, Place: "餐厅", State: "备用", Unit: "包"}
	stock.Id = id(act(1, stock, false))
	stock.Revision = 1
	stock.Quantity = 0
	stock.Place = "客厅"
	act(2, stock, true)
	act(1, stock, false)
	act(1, stock, true)
	parties := []models.FamilyParty{{Name: "甲家", People: []string{"甲"}}, {Name: "乙家", People: []string{"乙"}}}
	trip := id(act(1, Req{Action: "create", Name: "虚构出游", Parties: parties}, false))
	invite := Req{Action: "invite", Id: trip, Revision: 1, Party: 1, Alias: "乙"}
	code := act(1, invite, false).(string)
	join := Req{Action: "join", Code: code}
	act(2, join, false)
	act(3, join, true)
	charge := Req{Action: "charge", Id: trip, Revision: 1, Charge: &models.FamilyCharge{Amount: 10000, Date: "2025-02-01", PaidBy: 0, Name: "午饭", Included: [][]string{{"甲"}, {"乙"}}, Shares: []int64{5000, 5000}}}
	act(2, charge, false)
	zero := 0
	charge.Index = &zero
	charge.Revision = 2
	charge.Charge.Name = "聚餐"
	act(2, charge, true)
	act(1, charge, false)
	act(1, charge, true)
	review := Req{Action: "review", Id: trip, Revision: 3, Lines: []models.FamilySettlementLine{{From: 1, To: 0, Amount: 5000}}}
	act(1, review, false)
	charge.Revision = 4
	act(1, charge, true)
	act(1, Req{Action: "reopen", Id: trip, Revision: 4}, false)
	review.Revision = 5
	act(1, review, false)
	act(1, Req{Action: "confirm", Id: trip, Revision: 6}, false)
	charge.Revision = 7
	act(1, charge, true)
	t.Run("anonymous activity", func(t *testing.T) {
		guestTrip := id(act(1, Req{Action: "create", Name: "测试访客", Parties: parties}, false))
		link := Req{Action: "guestInvite", Id: guestTrip, Party: 1, Alias: "丙", Revision: 1}
		act(2, link, true)
		g := models.FamilyGuestRequest{Action: "open", Device: strings.Repeat("a", 64), Code: code}
		denied := func(r models.FamilyGuestRequest) { t.Helper(); _, e := OpenFamilyGuest(nil, r); require.Error(t, e) }
		denied(g)
		g.Code = act(1, link, false).(string)
		require.NoError(t, db.DoTransaction(nil, func(s datastore.DatabaseSession) error {
			_, e := s.Where("hash=?", "link:"+inviteHash(g.Code)).Cols("until").Update(&models.FamilyTicket{Until: 1})
			return e
		}))
		denied(g)
		g.Code = act(1, link, false).(string)
		act(3, Req{Action: "join", Code: g.Code}, true)
		g.Action = "charge"
		g.Revision = 1
		g.Charge = charge.Charge
		denied(g)
		g.Action = "open"
		g.Charge = nil
		var wg sync.WaitGroup
		winners := make(chan string, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(r models.FamilyGuestRequest) {
				defer wg.Done()
				r.Device = strings.Repeat(strconv.Itoa(i), 64)
				if _, e := OpenFamilyGuest(nil, r); e == nil {
					winners <- r.Device
				}
			}(g)
		}
		wg.Wait()
		close(winners)
		require.Len(t, winners, 1)
		denied(g)
		g.Device = <-winners
		guest := func() models.FamilyActivity {
			t.Helper()
			v, e := OpenFamilyGuest(nil, g)
			require.NoError(t, e)
			m := v.(core.O)
			require.Len(t, m, 4)
			require.Equal(t, false, m["organizer"])
			require.Equal(t, 1, m["party"])
			a := m["activity"].(models.FamilyActivity)
			require.Equal(t, guestTrip, a.Id)
			return a
		}
		require.Empty(t, guest().Charges)
		g.Action = "confirm"
		denied(g)
		g.Action = "charge"
		g.Charge = charge.Charge
		g.Charge.Author = "冒充"
		require.Equal(t, "丙", guest().Charges[0].Author)
		denied(g)
		link.Revision = 2
		pending := models.FamilyGuestRequest{Action: "open", Code: act(1, link, false).(string), Device: g.Device}
		review.Id = guestTrip
		review.Revision = 2
		act(1, review, false)
		denied(pending)
		g.Revision = 3
		denied(g)
		act(1, Req{Action: "confirm", Id: guestTrip, Revision: 3}, false)
		g.Revision = 4
		denied(g)
		g.Action = "open"
		require.Equal(t, "已确认", guest().State)
	})
	account := func(kind string, amount int64) int64 {
		v, e := WithFamily(nil, uid, models.FamilyAccountRequest{FamilyNameRequest: models.FamilyNameRequest{Name: kind}, AccountType: kind, OpeningDate: "2025-01-01", Opening: amount}, (*FamilySession).AddAccount)
		require.NoError(t, e)
		return id(v)
	}
	cash, ar := account("cash", 30000), account("receivable", 0)
	post := func(r models.FamilySplitRequest) (any, error) {
		return WithFamily(nil, uid, r, (*FamilySession).SplitBook)
	}
	_, e := post(models.FamilySplitRequest{Name: "手工", Paid: 50, Share: 50, Date: "2025-02-01", Receivable: ar})
	require.Error(t, e)
	r := models.FamilySplitRequest{Activity: trip, Revision: 7, Receivable: ar, Payments: []models.FamilyPayment{{Bank: cash}}}
	record, e := post(r)
	require.NoError(t, e)
	again, e := post(r)
	require.NoError(t, e)
	require.Equal(t, record, again)
	_, e = post(models.FamilySplitRequest{Id: id(record), Revision: 1, Date: "2025-02-02", Paid: 5000, Payments: r.Payments})
	require.NoError(t, e)
	require.NoError(t, db.DoTransaction(nil, func(s datastore.DatabaseSession) error {
		var a models.FamilyActivity
		_, e := s.ID(trip).Get(&a)
		require.NoError(t, e)
		require.Len(t, a.Charges, 1)
		require.Equal(t, "乙", a.Charges[0].Author)
		for k, v := range map[int64]int64{cash: 25000, ar: 0} {
			var acc models.Account
			_, e = s.ID(k).Get(&acc)
			require.NoError(t, e)
			require.Equal(t, v, acc.Balance)
		}
		return nil
	}))

	t.Run("exact prices for eight attendees", func(t *testing.T) {
		people := [][]string{{"甲", "乙", "丙"}, {"丁", "戊", "己"}, {"庚", "辛"}}
		families := []models.FamilyParty{{Name: "我家", People: people[0]}, {Name: "张家", People: people[1]}, {Name: "李家", People: people[2]}}
		event := id(act(1, Req{Action: "create", Name: "虚构景区", Parties: families}, false))
		code := act(1, Req{Action: "guestInvite", Id: event, Revision: 1, Alias: "小张", Party: 1}, false).(string)
		guest := models.FamilyGuestRequest{Action: "open", Device: strings.Repeat("b", 64), Code: code}
		_, err := OpenFamilyGuest(nil, guest)
		require.NoError(t, err)
		newTicket := func() *models.FamilyCharge {
			return &models.FamilyCharge{Date: "2025-04-01", Name: "门票", Amount: 61500, PaidBy: 0, Included: append([][]string{}, people...), Shares: []int64{30000, 25500, 6000}, Exact: [][]int64{{12000, 12000, 6000}, {12000, 12000, 1500}, {0, 6000}}}
		}
		for _, mutate := range []func(*models.FamilyCharge){
			func(c *models.FamilyCharge) { c.Amount++ },
			func(c *models.FamilyCharge) { c.Amount-- },
			func(c *models.FamilyCharge) { c.Exact[2] = []int64{-1, 6001} },
			func(c *models.FamilyCharge) { c.Exact[2] = []int64{6000} },
			func(c *models.FamilyCharge) { c.Exact = c.Exact[:2] },
			func(c *models.FamilyCharge) { c.Shares[0]--; c.Shares[1]++ },
			func(c *models.FamilyCharge) { c.ByPeople = true },
			func(c *models.FamilyCharge) { c.Included[2] = []string{"辛", "庚"} },
			func(c *models.FamilyCharge) { c.Exact = nil },
		} {
			c := newTicket()
			mutate(c)
			act(1, Req{Action: "charge", Id: event, Revision: 1, Charge: c}, true)
		}
		guest.Action = "charge"
		guest.Revision = 1
		guest.Charge = newTicket()
		guest.Charge.Exact[2] = []int64{100, 5900}
		_, err = OpenFamilyGuest(nil, guest)
		require.NoError(t, err)
		edit := Req{Action: "charge", Id: event, Revision: 2, Index: &zero, Charge: newTicket()}
		act(1, edit, false)
		guest.Action = "open"
		view, err := OpenFamilyGuest(nil, guest)
		require.NoError(t, err)
		c := view.(core.O)["activity"].(models.FamilyActivity).Charges[0]
		require.Equal(t, "小张", c.Author)
		require.Equal(t, newTicket().Exact, c.Exact)
		lines := []models.FamilySettlementLine{{From: 1, To: 0, Amount: 25500}, {From: 2, To: 0, Amount: 6000}}
		act(1, Req{Action: "review", Id: event, Revision: 3, Lines: lines}, false)
		act(1, Req{Action: "confirm", Id: event, Revision: 4}, false)
		edit.Revision = 5
		act(1, edit, true)
		bank := account("cash", 100000)
		result, err := post(models.FamilySplitRequest{Activity: event, Revision: 5, Receivable: ar, Payments: []models.FamilyPayment{{Bank: bank}}})
		require.NoError(t, err)
		require.NoError(t, db.DoTransaction(nil, func(s datastore.DatabaseSession) error {
			var b models.FamilySplitBook
			ok, e := s.ID(id(result)).Get(&b)
			require.NoError(t, e)
			require.True(t, ok)
			require.EqualValues(t, 30000, b.Share)
			require.Len(t, b.Lines, 2)
			for k, v := range map[int64]int64{bank: 38500, ar: 31500} {
				var acc models.Account
				_, e = s.ID(k).Get(&acc)
				require.NoError(t, e)
				require.Equal(t, v, acc.Balance)
			}
			return nil
		}))
	})
	t.Run("household stock assignment", func(t *testing.T) {
		require.NoError(t, db.DoTransaction(nil, func(s datastore.DatabaseSession) error {
			for _, m := range []models.FamilyMember{{FamilyId: 1, MemberId: 31, Name: "小七", RealName: "测试真名", Scope: "none"}, {FamilyId: 99, MemberId: 32, Name: "外部", Scope: "none"}} {
				_, err := s.Insert(&m)
				if err != nil {
					return err
				}
			}
			return nil
		}))
		input := Req{Action: "stock", Name: "测试文具", Quantity: 1, Unit: "件", State: "在用", Place: "书房", Assignment: &models.StockAssignment{Buyer: "1", Users: []string{"31", "1"}}}
		input.Id = id(act(1, input, false))
		input.Revision = 1
		get := func() models.FamilyStock {
			res := act(1, Req{Action: "list"}, false).(core.O)
			require.Len(t, res["directory"], 2)
			for _, entry := range res["directory"].([]core.O) {
				require.NotContains(t, entry, "realName")
			}
			for _, item := range res["items"].([]models.FamilyStock) {
				if item.Id == input.Id {
					return item
				}
			}
			t.Fatal("missing item")
			return models.FamilyStock{}
		}
		require.Equal(t, *input.Assignment, get().Assignment)
		for _, bad := range []*models.StockAssignment{{Buyer: "32"}, {Users: []string{"32"}}, {Users: []string{"31", "31"}}, {Users: []string{"031"}}} {
			input.Assignment = bad
			act(1, input, true)
		}
		input.Assignment = nil
		act(1, input, false)
		require.Equal(t, "1", get().Assignment.Buyer)
		input.Revision++
		input.Assignment = &models.StockAssignment{Users: []string{}}
		act(1, input, false)
		require.Empty(t, get().Assignment.Users)
		require.Empty(t, get().Assignment.Buyer)
	})
	t.Run("guest roster stays in one activity", func(t *testing.T) {
		event := id(act(1, Req{Action: "create", Name: "虚构露营", Parties: []models.FamilyParty{{Name: "甲家", People: []string{"甲"}}, {Name: "乙家", People: []string{"乙"}}, {Name: "丙家", People: []string{"丙"}}}}, false))
		code := act(1, Req{Action: "guestInvite", Id: event, Revision: 1, Party: 1, Alias: "乙"}, false).(string)
		g := models.FamilyGuestRequest{Action: "open", Device: strings.Repeat("c", 64), Code: code}
		guest := func(ok bool) models.FamilyActivity {
			res, err := OpenFamilyGuest(nil, g)
			if !ok {
				require.Error(t, err)
				return models.FamilyActivity{}
			}
			require.NoError(t, err)
			v := res.(core.O)
			require.NotContains(t, v, "directory")
			require.NotContains(t, v, "items")
			return v["activity"].(models.FamilyActivity)
		}
		guest(true)
		g.Action = "roster"
		g.Revision = 1
		g.People = []string{"乙", "乙"}
		guest(false)
		g.People = []string{"乙", "小乙"}
		a := guest(true)
		require.Equal(t, []string{"甲"}, a.Parties[0].People)
		require.Equal(t, g.People, a.Parties[1].People)
		require.Equal(t, []string{"丙"}, a.Parties[2].People)
		guest(false)
		act(1, Req{Action: "favorite", Id: event, Favorite: true}, false)
		saved := false
		for _, p := range act(1, Req{Action: "list"}, false).(core.O)["activities"].([]core.O) {
			if p["activity"].(models.FamilyActivity).Id == event {
				saved = p["favorite"].(bool)
			}
		}
		require.True(t, saved)
		fee := &models.FamilyCharge{Name: "门票", Date: "2025-01-02", Amount: 600, PaidBy: 0, Included: [][]string{{"甲"}, {"乙", "小乙"}, {"丙"}}, Shares: []int64{200, 300, 100}, Exact: [][]int64{{200}, {300, 0}, {100}}}
		act(1, Req{Action: "charge", Id: event, Revision: 2, Charge: fee}, false)
		g.Revision = 3
		g.People = []string{"乙"}
		guest(false)
		g.People = []string{"乙", "小乙", "新参加人"}
		a = guest(true)
		require.Equal(t, fee.Exact, a.Charges[0].Exact)
		require.Equal(t, fee.Included, a.Charges[0].Included)
		act(1, Req{Action: "review", Id: event, Revision: 4, Lines: []models.FamilySettlementLine{{From: 1, To: 0, Amount: 300}, {From: 2, To: 0, Amount: 100}}}, false)
		g.Revision = 5
		guest(false)
		act(1, Req{Action: "confirm", Id: event, Revision: 5}, false)
		g.Revision = 6
		guest(false)
	})
}
