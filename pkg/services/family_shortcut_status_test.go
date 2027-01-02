package services

import (
	"testing"

	"github.com/gin-gonic/gin/codec/json"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/models"
)

// Only the read path is implemented. Unexpected writes fail the test.
type shortcutStatusSession struct {
	datastore.DatabaseSession
	grant *models.FamilyShortcutGrant
}

func (s *shortcutStatusSession) Where(any, ...any) datastore.DatabaseSession   { return s }
func (s *shortcutStatusSession) OrderBy(any, ...any) datastore.DatabaseSession { return s }
func (s *shortcutStatusSession) Cols(...string) datastore.DatabaseSession      { return s }
func (s *shortcutStatusSession) In(string, ...any) datastore.DatabaseSession   { return s }
func (s *shortcutStatusSession) Get(dest ...any) (bool, error) {
	if s.grant == nil {
		return false, nil
	}
	*dest[0].(*models.FamilyShortcutGrant) = *s.grant
	return true, nil
}
func (s *shortcutStatusSession) Find(dest any, _ ...any) error {
	switch rows := dest.(type) {
	case *[]models.Account:
		*rows = []models.Account{{AccountId: 3862921679671918592, Name: "模拟现金"}, {AccountId: 102, Hidden: true}}
	case *[]models.Transaction:
	default:
		panic("unexpected query")
	}
	return nil
}

func TestShortcutSelectedAccounts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		grant *models.FamilyShortcutGrant
		want  string
	}{
		{"first or revoked", nil, "[]"},
		{"empty", &models.FamilyShortcutGrant{Accounts: []string{}}, "[]"},
		{"existing", &models.FamilyShortcutGrant{Accounts: []string{"3862921679671918592"}}, `["3862921679671918592"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := FamilySession{sess: &shortcutStatusSession{grant: tc.grant}, me: models.FamilyMember{MemberId: 1, Scope: "all"}}
			result, err := f.ManageShortcut(ShortcutManagement{Action: "status"})
			if err != nil {
				t.Fatal(err)
			}
			status := result.(map[string]any)
			accounts := status["accounts"].([]ShortcutChoice)
			if len(accounts) != 1 || accounts[0].ID != "3862921679671918592" {
				t.Fatal(accounts)
			}
			b, err := json.API.Marshal(status["selected"])
			if err != nil || string(b) != tc.want {
				t.Fatalf("selected=%s, want %s, error %v", b, tc.want, err)
			}
		})
	}
}
