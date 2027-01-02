package services

import (
	"testing"

	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
	"github.com/stretchr/testify/require"
)

func TestShortcutAccountIsolation(t *testing.T) {
	original, ids, version := datastore.Container, uuid.Container, settings.FamilyFinanceVersion
	defer func() { datastore.Container, uuid.Container, settings.FamilyFinanceVersion = original, ids, version }()
	datastore.Container = &datastore.DataStoreContainer{}
	uuid.Container = &uuid.UuidContainer{}
	settings.FamilyFinanceVersion = "local"
	cfg := &settings.Config{UuidGeneratorType: settings.InternalUuidGeneratorType, DatabaseConfig: &settings.DatabaseConfig{DatabaseType: settings.Sqlite3DbType, DatabasePath: t.TempDir() + "/local.db", MaxOpenConnection: 1}}
	require.NoError(t, uuid.InitializeUuidGenerator(cfg))
	require.NoError(t, datastore.InitializeDataStore(cfg))
	db := datastore.Container.UserDataStore.Choose(0)
	require.NoError(t, db.SyncStructs(new(models.FamilyMember), new(models.User), new(models.Account), new(models.Transaction), new(models.FamilyShortcutGrant), new(models.TransactionCategory)))
	require.NoError(t, db.DoTransaction(nil, func(s datastore.DatabaseSession) error {
		for i, name := range []string{"mock_a", "mock_b"} {
			id := int64(i + 1)
			uid := id + 10
			for _, row := range []any{&models.User{Uid: uid, Username: name, Email: name + "@example.invalid", Nickname: name}, &models.FamilyMember{MemberId: id, FamilyId: 1, Uid: &uid, Name: name, Scope: "all"}, &models.Account{AccountId: 100 + id, Uid: 1, Name: name, OwnerMemberId: id}} {
				if _, err := s.Insert(row); err != nil {
					return err
				}
			}
		}
		return nil
	}))
	grant := func(uid int64, expected string, account string) string {
		v, err := WithFamily(nil, uid, ShortcutManagement{Action: "issue", Accounts: []string{account}, ExpectedMember: expected}, (*FamilySession).ManageShortcut)
		require.NoError(t, err)
		return "Bearer " + v.(map[string]any)["token"].(string)
	}
	check := func(k, id string) {
		t.Helper()
		data, err := UseShortcut(nil, k, nil)
		require.NoError(t, err)
		opts := data.(ShortcutOptions)
		require.Len(t, opts.Accounts, 1)
		require.Equal(t, id, opts.Accounts[0].ID)
	}
	a := grant(11, "1", "101")
	b := grant(12, "2", "102")
	check(a, "101")
	check(b, "102")
	for _, op := range []string{"issue", "revoke"} {
		_, err := WithFamily(nil, 11, ShortcutManagement{Action: op, Accounts: []string{"102"}, ExpectedMember: "2"}, (*FamilySession).ManageShortcut)
		require.Error(t, err)
	}
	check(a, "101")
	check(b, "102")
	next := grant(12, "2", "102")
	check(next, "102")
	check(a, "101")
	_, err := UseShortcut(nil, b, nil)
	require.Error(t, err)
	_, err = WithFamily(nil, 12, ShortcutManagement{Action: "revoke", ExpectedMember: "2"}, (*FamilySession).ManageShortcut)
	require.NoError(t, err)
	check(a, "101")
	_, err = UseShortcut(nil, next, nil)
	require.Error(t, err)
}
