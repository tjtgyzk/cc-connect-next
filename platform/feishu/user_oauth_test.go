package feishu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/timmyagentic/cc-connect-next/core"
)

func newTestUserOAuth(t *testing.T, tokenURL string) *feishuUserOAuth {
	t.Helper()
	return &feishuUserOAuth{
		appID:      "cli_test",
		appSecret:  "secret",
		domain:     tokenURL,
		redirect:   "https://example.com/feishu/oauth/callback",
		scopes:     defaultLarkOAuthScopes,
		cacheDir:   t.TempDir(),
		callbackPA: defaultLarkOAuthCallbackPath,
		client:     &http.Client{Timeout: 5 * time.Second},
		now:        time.Now,
		pending:    make(map[string]*feishuOAuthPending),
	}
}

func TestFeishuUserOAuthRequiresAuthorizationForDocumentLinks(t *testing.T) {
	p := &Platform{userOAuth: newTestUserOAuth(t, "http://127.0.0.1")}
	cases := []struct {
		text string
		want bool
	}{
		{"帮我看下 https://example.feishu.cn/docx/ABC123", true},
		{"https://example.larksuite.com/wiki/wikiToken", true},
		{"https://example.feishu.cn/sheets/sht123", true},
		{"查询nio prod 13261303345账号信息，写入到飞书文档中", true},
		{"https://example.feishu.cn/im/chat/oc_123", false},
		{"查一下 alps stg 物料号", false},
	}
	for _, tc := range cases {
		got := p.RequiresUserAuthorization(&core.Message{Content: tc.text})
		if got != tc.want {
			t.Fatalf("RequiresUserAuthorization(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
	if (&Platform{}).RequiresUserAuthorization(&core.Message{Content: "https://example.feishu.cn/docx/ABC"}) {
		t.Fatal("unconfigured platform must not require authorization")
	}
}

func TestFeishuUserOAuthRefreshesCachedTokenPerOpenID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/open-apis/authen/v2/oauth/token" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body["grant_type"] != "refresh_token" || body["refresh_token"] != "old-rt" {
			t.Errorf("unexpected refresh payload: %#v", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":                     0,
			"access_token":             "new-at",
			"refresh_token":            "new-rt",
			"expires_in":               3600,
			"refresh_token_expires_in": 86400,
		})
	}))
	defer srv.Close()

	m := newTestUserOAuth(t, srv.URL)
	openID := "ou_user_1"
	if err := m.storeToken(feishuUserOAuthToken{
		OpenID:           openID,
		AccessToken:      "old-at",
		RefreshToken:     "old-rt",
		ExpiresAt:        time.Now().Add(-time.Hour),
		RefreshExpiresAt: time.Now().Add(24 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	token, err := m.EnsureToken(context.Background(), openID, false, nil)
	if err != nil {
		t.Fatalf("EnsureToken() error = %v", err)
	}
	if token != "new-at" {
		t.Fatalf("token = %q, want new-at", token)
	}
	cached, ok := m.loadToken(openID)
	if !ok || cached.AccessToken != "new-at" || cached.RefreshToken != "new-rt" {
		t.Fatalf("cache was not rotated: %+v", cached)
	}
}

func TestFeishuUserOAuthAuthorizationCodeFlowPerOpenID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body["grant_type"] != "authorization_code" || body["code"] != "code-123" {
			t.Errorf("unexpected code payload: %#v", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":                     0,
			"access_token":             "flow-at",
			"refresh_token":            "flow-rt",
			"expires_in":               3600,
			"refresh_token_expires_in": 86400,
		})
	}))
	defer srv.Close()

	m := newTestUserOAuth(t, srv.URL)
	p := &Platform{userOAuth: m}
	authURLCh := make(chan string, 1)
	notify := func(key core.MsgKey, args ...interface{}) {
		if key == core.MsgLarkCLIOAuthRequired && len(args) > 0 {
			if s, ok := args[0].(string); ok {
				authURLCh <- s
			}
		}
	}
	resultCh := make(chan struct {
		token string
		err   error
	}, 1)
	go func() {
		env, err := p.EnsureUserTokenEnv(context.Background(), core.SessionUserContext{
			Platform: "feishu", UserID: "ou_flow",
		}, true, notify)
		token := ""
		if len(env) == 1 {
			token = env[0]
		}
		resultCh <- struct {
			token string
			err   error
		}{token, err}
	}()

	var authURL string
	select {
	case authURL = <-authURLCh:
	case <-time.After(3 * time.Second):
		t.Fatal("authorization link was not sent")
	}
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("client_id") != "cli_test" || q.Get("response_type") != "code" {
		t.Fatalf("unexpected authorization URL: %s", authURL)
	}
	state := q.Get("state")
	if state == "" {
		t.Fatal("authorization URL has no state")
	}
	callback := m.redirect + "?code=code-123&state=" + url.QueryEscape(state)
	if !p.HandleUserOAuthCallback(&core.Message{Content: "授权完成 " + callback}) {
		t.Fatal("callback URL was not handled")
	}

	select {
	case res := <-resultCh:
		if res.err != nil {
			t.Fatalf("EnsureUserTokenEnv() error = %v", res.err)
		}
		if res.token != "LARKSUITE_CLI_USER_ACCESS_TOKEN=flow-at" {
			t.Fatalf("env = %q", res.token)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("oauth flow did not finish")
	}
	cached, ok := m.loadToken("ou_flow")
	if !ok || cached.AccessToken != "flow-at" || cached.RefreshToken != "flow-rt" {
		t.Fatalf("token was not cached per open_id: %+v", cached)
	}
}
