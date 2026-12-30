package services

import (
	"testing"

	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
	"github.com/stretchr/testify/require"
)

func TestFamilyRealNameLifecycle(t *testing.T) {
	original, ids, version := datastore.Container, uuid.Container, settings.FamilyFinanceVersion
	defer func() { datastore.Container, uuid.Container, settings.FamilyFinanceVersion = original, ids, version }()
	datastore.Container = &datastore.DataStoreContainer{}
	uuid.Container = &uuid.UuidContainer{}
	settings.FamilyFinanceVersion = "local"
	cfg := &settings.Config{UuidGeneratorType: settings.InternalUuidGeneratorType, DatabaseConfig: &settings.DatabaseConfig{DatabaseType: settings.Sqlite3DbType, DatabasePath: t.TempDir() + "/local.db", MaxOpenConnection: 1}}
	require.NoError(t, uuid.InitializeUuidGenerator(cfg))
	require.NoError(t, datastore.InitializeDataStore(cfg))
	db := datastore.Container.UserDataStore.Choose(0)
	require.NoError(t, db.SyncStructs(new(models.FamilyMember), new(models.User), new(models.Account), new(models.Transaction)))
	uid, other := int64(10), int64(20)
	require.NoError(t, db.DoTransaction(nil, func(s datastore.DatabaseSession) error {
		_, e := s.Insert(&models.User{Uid: uid, Username: "fiction", Nickname: "昵称甲"})
		require.NoError(t, e)
		for _, r := range []models.FamilyMember{
			{MemberId: 1, FamilyId: 1, Uid: &uid, Name: "昵称甲", Admin: true, Scope: "all"},
			{MemberId: 2, FamilyId: 1, Uid: &other, Name: "昵称乙", Scope: "own"},
			{MemberId: 3, FamilyId: 3, Name: "另一个家庭", Scope: "own"},
		} {
			_, e = s.Insert(&r)
			require.NoError(t, e)
		}
		_, e = s.Insert(&models.Account{AccountId: 44, Uid: 1, OwnerMemberId: 1, Name: "测试甲·银行"})
		require.NoError(t, e)
		_, e = s.Insert(&models.Transaction{TransactionId: 55, Uid: 1, AccountId: 44, BeneficiaryId: 1, Amount: 789})
		return e
	}))
	set := func(u, id int64, n string) error {
		_, e := WithFamily(nil, u, models.FamilyRealNameRequest{FamilyMemberIdRequest: models.FamilyMemberIdRequest{MemberId: id}, RealName: n}, (*FamilySession).SetRealName)
		return e
	}
	require.Error(t, set(other, 1, "越权"))
	require.Error(t, set(uid, 3, "跨家庭"))
	require.Error(t, set(uid, 1, "家庭共同"))
	require.NoError(t, set(uid, 1, " 测试甲 "))
	require.Error(t, set(uid, 2, "测试甲"))
	require.NoError(t, set(uid, 2, "测试乙"))
	_, e := WithFamily(nil, uid, models.FamilyMemberRequest{FamilyNameRequest: models.FamilyNameRequest{Name: "昵称丙"}, RealName: "测试丙", FamilyAccess: models.FamilyAccess{Scope: "none"}}, (*FamilySession).AddMember)
	require.NoError(t, e)
	users := UserService{ServiceUsingDB: NewServiceUsingDB(datastore.Container)}
	_, _, e = users.UpdateUser(nil, &models.User{Uid: uid, Nickname: "新昵称"}, false, false)
	require.NoError(t, e)
	var members []models.FamilyMember
	require.NoError(t, db.DoTransaction(nil, func(s datastore.DatabaseSession) error {
		require.NoError(t, s.Where("family_id=?", 1).OrderBy("member_id").Find(&members))
		require.Len(t, members, 3)
		require.Equal(t, "新昵称", members[0].Name)
		require.Equal(t, "测试甲", members[0].RealName)
		require.True(t, members[0].Admin)
		require.Equal(t, "all", members[0].Scope)
		var a models.Account
		ok, err := s.ID(44).Get(&a)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, "测试甲·银行", a.Name)
		require.EqualValues(t, 1, a.OwnerMemberId)
		var tr models.Transaction
		ok, err = s.ID(55).Get(&tr)
		require.NoError(t, err)
		require.True(t, ok)
		require.EqualValues(t, 1, tr.BeneficiaryId)
		require.EqualValues(t, 789, tr.Amount)
		return nil
	}))
	b := fixtureOpening(t)
	p := parseOpening(b, members)
	require.Empty(t, p.Problems)
	require.NotEmpty(t, parseOpening(changeOpening(t, b, "导入设置", "C9", "新昵称"), members).Problems)
	members[0].RealName = ""
	require.NotEmpty(t, parseOpening(b, members).Problems)
}
