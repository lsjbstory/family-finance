package services

import (
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestCommunityAdmin(t *testing.T) {
	path := t.TempDir() + "/admin"
	old := "fiction-only-bootstrap"
	_, e := adminAuth(path, "", SystemRequest{})
	require.Error(t, e)
	change, e := adminAuth(path, old, SystemRequest{Action: "login", Password: old})
	require.NoError(t, e)
	require.True(t, change)
	_, e = adminAuth(path, old, SystemRequest{Action: "rotate", Password: old, New: "short"})
	require.Error(t, e)
	next := "fiction-only-password"
	_, e = adminAuth(path, old, SystemRequest{Action: "rotate", Password: old, New: next})
	require.NoError(t, e)
	_, e = adminAuth(path, old, SystemRequest{Password: old})
	require.Error(t, e)
	change, e = adminAuth(path, "", SystemRequest{Password: next})
	require.NoError(t, e)
	require.False(t, change)
	require.NotEqual(t, activationHash("a", "abc"), activationHash("b", "abc"))
	require.NotEqual(t, activationHash("a", "abc"), inviteHash("abc"))
}
func TestOpeningMemberAliases(t *testing.T) {
	b := fixtureOpening(t)
	people := []models.FamilyMember{{MemberId: 11, Name: "昵称", RealName: "测试甲"}, {MemberId: 12, Name: "昵称", RealName: "测试乙"}, {MemberId: 13, Name: "昵称", RealName: "测试丙"}, {MemberId: 14, Name: "昵称", RealName: "测试丁"}}
	b = changeOpening(t, b, "期初采集", "D6", "测试丁")
	p := parseOpening(b, people)
	require.Empty(t, p.Problems)
	require.Equal(t, int64(14), p.Accounts[0].Request.OwnerId)
	people[3].Disabled = true
	require.NotEmpty(t, parseOpening(b, people).Problems)
}
