package services

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func fixtureOpening(t *testing.T) []byte {
	b, e := os.ReadFile("../../testdata/family_opening.xlsx")
	require.NoError(t, e)
	return b
}
func changeOpening(t *testing.T, b []byte, sheet, cell, value string) []byte {
	f, e := excelize.OpenReader(bytes.NewReader(b))
	require.NoError(t, e)
	defer f.Close()
	if strings.HasPrefix(value, "=") {
		e = f.SetCellFormula(sheet, cell, value)
	} else {
		e = f.SetCellStr(sheet, cell, value)
	}
	require.NoError(t, e)
	buf, e := f.WriteToBuffer()
	require.NoError(t, e)
	return buf.Bytes()
}
func TestOpeningValidation(t *testing.T) {
	b := fixtureOpening(t)
	members := []models.FamilyMember{{MemberId: 1, Name: "昵称", RealName: "测试甲"}, {MemberId: 2, Name: "昵称", RealName: "测试乙"}, {MemberId: 3, Name: "昵称", RealName: "测试丙"}}
	p := parseOpening(b, members)
	require.Empty(t, p.Problems)
	require.Len(t, p.Accounts, 70)
	require.Len(t, p.Classes, 93)
	for _, date := range []string{"2027-01-01T00:00:00.000Z", "46388"} {
		q := parseOpening(changeOpening(t, b, "导入设置", "C7", date), members)
		require.Equal(t, "2027-01-01", q.Date)
	}
	require.NotEmpty(t, parseOpening([]byte("not a workbook"), members).Problems)
	for _, a := range [][3]string{{"期初采集", "F6", ""}, {"期初采集", "F6", "-1"}, {"期初采集", "F6", "1.234"}, {"期初采集", "F6", "=1+2"}, {"期初采集", "E6", "待核实"}, {"期初采集", "N6", "A002"}, {"期初采集", "C6", "虚构账户7"}, {"导入设置", "C10", "测试甲"}, {"转账分类", "C7", "xxx"}, {"收入分类", "K6", "暂不建"}, {"剩余分期", "C6", "200"}, {"剩余分期", "B6", "A001"}, {"支出分类", "G7", "无效用途"}} {
		p = parseOpening(changeOpening(t, b, a[0], a[1], a[2]), members)
		require.NotEmpty(t, p.Problems, a)
	}
	p = parseOpening(changeOpening(t, b, "期初采集", "E6", "暂不建"), members)
	require.Empty(t, p.Problems)
	require.Len(t, p.Accounts, 69)
}
func TestOpeningDatabase(t *testing.T) {
	oldDB, oldID := datastore.Container, uuid.Container
	datastore.Container = &datastore.DataStoreContainer{}
	uuid.Container = &uuid.UuidContainer{}
	defer func() { datastore.Container = oldDB; uuid.Container = oldID }()
	cfg := &settings.Config{UuidGeneratorType: settings.InternalUuidGeneratorType, DatabaseConfig: &settings.DatabaseConfig{DatabaseType: settings.Sqlite3DbType, DatabasePath: t.TempDir() + "/fiction.db", MaxOpenConnection: 1}}
	require.NoError(t, uuid.InitializeUuidGenerator(cfg))
	require.NoError(t, datastore.InitializeDataStore(cfg))
	db := datastore.Container.UserDataStore.Choose(0)
	require.NoError(t, db.SyncStructs(new(models.FamilyMember), new(models.Account), new(models.TransactionCategory), new(models.Transaction)))
	tx := func(fn func(datastore.DatabaseSession) error) {
		t.Helper()
		require.NoError(t, db.DoTransaction(nil, fn))
	}
	tx(func(s datastore.DatabaseSession) error {
		for i, n := range []string{"测试甲", "测试乙", "测试丙"} {
			id := int64(i + 1)
			_, e := s.Insert(&models.FamilyMember{FamilyId: 1, MemberId: id, Uid: &id, Name: "昵称" + n, RealName: n, Admin: i == 0, Scope: "all"})
			if e != nil {
				return e
			}
		}
		_, e := s.Insert(&models.Account{Uid: 2, AccountId: 999, Name: "虚构账户6", Balance: 42})
		return e
	})
	b := fixtureOpening(t)
	call := func(uid int64, data []byte, confirm string) (any, error) {
		return WithFamily(nil, uid, OpeningRequest{File: data, Confirm: confirm}, (*FamilySession).Opening)
	}
	_, e := call(2, b, "")
	require.Error(t, e)
	open := func(data []byte, confirm string) openingSummary {
		t.Helper()
		v, e := call(1, data, confirm)
		require.NoError(t, e)
		return v.(openingSummary)
	}
	count := func(n int64) {
		t.Helper()
		tx(func(s datastore.DatabaseSession) error {
			for _, m := range []any{new(models.Account), new(models.Transaction), new(models.TransactionCategory)} {
				got, e := s.Where("uid=?", 1).Count(m)
				require.NoError(t, e)
				want := n
				if _, ok := m.(*models.TransactionCategory); ok && n > 0 {
					want = 93
				}
				require.Equal(t, want, got)
			}
			return nil
		})
	}
	future := changeOpening(t, b, "导入设置", "C7", "2099-01-01")
	future = changeOpening(t, future, "剩余分期", "E6", "2099-02")
	fp := open(future, "")
	require.True(t, fp.Future, fp.Problems)
	require.NotEmpty(t, open(future, fp.Preview).Problems)
	p := open(b, "")
	require.Empty(t, p.Problems)
	require.NotEmpty(t, p.Preview)
	require.Equal(t, 23, p.Parents)
	require.Equal(t, 70, p.Children)
	require.Equal(t, 1, p.Plans)
	require.NotEmpty(t, open(changeOpening(t, b, "期初采集", "F6", "100"), p.Preview).Problems)
	count(0)
	tx(func(s datastore.DatabaseSession) error {
		_, e := s.Exec("CREATE TRIGGER break_import BEFORE INSERT ON account WHEN NEW.name='虚构账户10' BEGIN SELECT RAISE(ABORT,'test rollback'); END")
		return e
	})
	_, e = call(1, b, p.Preview)
	require.Error(t, e)
	count(0)
	tx(func(s datastore.DatabaseSession) error { _, e := s.Exec("DROP TRIGGER break_import"); return e })
	done := open(b, p.Preview)
	require.True(t, done.Saved)
	count(70)
	require.NotEmpty(t, open(b, p.Preview).Problems)
	count(70)
	tx(func(s datastore.DatabaseSession) error {
		var a []models.Account
		require.NoError(t, s.Where("uid=?", 1).Find(&a))
		var total int64
		plans := 0
		for _, v := range a {
			require.NotNil(t, v.Extend)
			require.NotEmpty(t, v.Extend.FamilyOpeningCode)
			require.Positive(t, v.DisplayOrder)
			total += v.Balance
			if v.Extend != nil {
				plans += len(v.Extend.FamilyPlans)
			}
			if v.Category.IsLiability() {
				require.Equal(t, int64(-10001), v.Balance)
			}
		}
		require.Equal(t, 1, plans)
		require.Equal(t, done.Net, openingYuan(total))
		var other models.Account
		found, e := s.ID(999).Get(&other)
		require.NoError(t, e)
		require.True(t, found)
		require.Equal(t, int64(42), other.Balance)
		return nil
	})
}

func TestOpeningNamedOwnersAndExcelTails(t *testing.T) {
	b := fixtureOpening(t)
	members := []models.FamilyMember{{MemberId: 1, Name: "昵称", RealName: "测试甲"}, {MemberId: 2, Name: "昵称", RealName: "测试乙"}, {MemberId: 3, Name: "昵称", RealName: "测试丙"}}
	b = changeOpening(t, b, "期初采集", "D6", "测试乙")
	f, err := excelize.OpenReader(bytes.NewReader(b))
	require.NoError(t, err)
	defer f.Close()
	require.NoError(t, f.SetCellDefault("期初采集", "F6", "122.34999999999998"))
	buf, err := f.WriteToBuffer()
	require.NoError(t, err)
	p := parseOpening(buf.Bytes(), members)
	require.Empty(t, p.Problems)
	require.EqualValues(t, 2, p.Accounts[0].Request.OwnerId)
	require.EqualValues(t, 12235, p.Accounts[0].Request.Opening)
	require.NotEmpty(t, parseOpening(changeOpening(t, b, "期初采集", "D6", "未知成员"), members).Problems)
	require.NotEmpty(t, parseOpening(changeOpening(t, b, "期初采集", "F6", "122.34999999999998"), members).Problems)
	for _, s := range []string{"0.001", "1.234", "2.345000000001", "0.000000010", "-0.0000000001"} {
		require.Equal(t, s, normalizeExcelAmount(s))
	}
}
