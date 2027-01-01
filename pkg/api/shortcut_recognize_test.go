package api

import (
	"context"
	"encoding/json/v2"
	"github.com/mayswind/ezbookkeeping/pkg/services"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"strings"
	"testing"
)

type shortcutTransport func(*http.Request) (*http.Response, error)

func (f shortcutTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestShortcutRecognition(t *testing.T) {
	opts := services.ShortcutOptions{
		Accounts:      []services.ShortcutChoice{{ID: "918888889", Name: "虚构卡"}},
		Beneficiaries: []services.ShortcutChoice{{ID: "-1", Name: "家庭共同"}, {ID: "222222222", Name: "测试乙"}},
		Categories:    []services.ShortcutChoice{{ID: "123456789", Name: "午餐", Group: "餐饮"}},
	}
	input := recognitionInput{Text: "测试乙 虚构卡 13800000000 实付12.80元", Account: "918888889", Fen: 1280, Roles: map[string]string{"222222222": "孩子"}}
	content := `{"status":"paid","fen":1280,"cats":["C1"],"person":"shared","note":"午餐","time":"2027-01-01T00:00"}`
	finish := "stop"
	client := &http.Client{Transport: shortcutTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "https://api.deepseek.com/chat/completions", r.URL.String())
		require.Equal(t, "Bearer fictional", r.Header.Get("Authorization"))
		b, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		for _, s := range []string{"fictional", "918888889", "222222222", "123456789", "虚构卡", "测试乙", "13800000000"} {
			require.NotContains(t, string(b), s)
		}
		require.Contains(t, string(b), "12.80")
		payload, err := json.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": finish, "message": map[string]string{"content": content}}}})
		require.NoError(t, err)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(payload)))}, nil
	})}
	run := func() map[string]any {
		v, err := recognize(context.Background(), client, "fictional", input, opts)
		require.NoError(t, err)
		result := v.(map[string]any)
		require.Equal(t, false, result["recorded"])
		return result
	}
	original := content
	require.Equal(t, "-1", run()["beneficiaryId"])
	content = strings.Replace(original, "shared", "P1", 1)
	require.Equal(t, "222222222", run()["beneficiaryId"])
	for _, s := range []string{"", "{}", `{"status":"review"}`, strings.Replace(original, "1280", "1234", 1), strings.Replace(original, "C1", "C9", 1), strings.Replace(original, "2027", "2026", 1)} {
		content = s
		require.Equal(t, true, run()["review"])
	}
	finish = "length"
	_, err := recognize(context.Background(), client, "fictional", input, opts)
	require.Error(t, err)
}
