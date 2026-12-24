package feishu

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/timmyagentic/cc-connect-next/core"
)

const (
	defaultLarkOAuthScopes = "auth:user.id:read base:app:update board:whiteboard:node:create board:whiteboard:node:read " +
		"docs:document.comment:create docs:document.comment:delete docs:document.comment:read docs:document.comment:update " +
		"docs:document.comment:write_only docs:document.content:read docs:document.media:download docs:document.media:upload " +
		"docs:document:copy docs:document:export docs:document:import docs:event:subscribe docs:permission.member:apply " +
		"docs:permission.member:auth docs:permission.member:create docs:permission.member:delete docs:permission.member:retrieve " +
		"docs:permission.member:transfer docs:permission.setting:read docs:permission.setting:write_only docs:secure_label:readonly " +
		"docs:secure_label:write_only docx:document:create docx:document:readonly docx:document:write_only " +
		"drive:drive.metadata:readonly drive:file:download drive:file:upload drive:file:view_record:readonly drive:quota_detail:read_one " +
		"search:docs:read sheets:spreadsheet sheets:spreadsheet.meta:read sheets:spreadsheet.meta:write_only " +
		"sheets:spreadsheet:create sheets:spreadsheet:read sheets:spreadsheet:write_only " +
		"space:document:delete space:document:move space:document:retrieve space:document:shortcut space:folder:create " +
		"wiki:member:create wiki:member:retrieve wiki:member:update wiki:node:copy wiki:node:create wiki:node:move " +
		"wiki:node:read wiki:node:retrieve wiki:space:read wiki:space:retrieve wiki:space:write_only offline_access"
	defaultLarkOAuthCallbackPath = "/feishu/oauth/callback"
	defaultLarkOAuthCacheDir     = "~/.cc-connect-next/lark-cli-oauth"
	larkOAuthTimeout             = 5 * time.Minute
	larkOAuthRefreshSkew         = 2 * time.Minute
)

var feishuDocumentLinkRe = regexp.MustCompile(`(?i)https?://[^\s<>"']*(?:feishu\.cn|larksuite\.com)/(?:docx|docs|wiki|sheets|slides|base|drive|file)/`)

type feishuUserOAuthToken struct {
	OpenID           string    `json:"open_id"`
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token,omitempty"`
	ExpiresAt        time.Time `json:"expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at,omitempty"`
	Scope            string    `json:"scope,omitempty"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type feishuOAuthResult struct {
	code string
	err  string
}

type feishuOAuthPending struct {
	result chan feishuOAuthResult
}

// feishuUserOAuth implements the Feishu OAuth v2 authorization-code flow for
// per-user lark-cli access tokens. Tokens are cached per Feishu open_id.
type feishuUserOAuth struct {
	appID      string
	appSecret  string
	domain     string
	redirect   string
	scopes     string
	cacheDir   string
	callback   string
	callbackPA string
	client     *http.Client
	now        func() time.Time

	mu      sync.Mutex
	pending map[string]*feishuOAuthPending
	server  *http.Server

	scopeMu        sync.Mutex
	resolvedScopes string
}

func newFeishuUserOAuth(opts map[string]any, appID, appSecret, domain string) *feishuUserOAuth {
	if strings.TrimSpace(appID) == "" || strings.TrimSpace(appSecret) == "" {
		return nil
	}
	redirect := stringOption(opts, "lark_cli_oauth_redirect_uri")
	if redirect == "" {
		return nil
	}
	scopes := stringOption(opts, "lark_cli_oauth_scopes")
	if scopes == "" {
		scopes = "all"
	}
	cacheDir := stringOption(opts, "lark_cli_oauth_cache_dir")
	if cacheDir == "" {
		cacheDir = defaultLarkOAuthCacheDir
	}
	home, _ := os.UserHomeDir()
	cacheDir = expandHome(cacheDir, home)
	callbackPath := stringOption(opts, "lark_cli_oauth_callback_path")
	if callbackPath == "" {
		callbackPath = defaultLarkOAuthCallbackPath
	}
	callbackAddr := stringOption(opts, "lark_cli_oauth_callback_addr")
	if !strings.HasPrefix(callbackPath, "/") {
		callbackPath = "/" + callbackPath
	}
	return &feishuUserOAuth{
		appID:      strings.TrimSpace(appID),
		appSecret:  strings.TrimSpace(appSecret),
		domain:     strings.TrimRight(strings.TrimSpace(domain), "/"),
		redirect:   redirect,
		scopes:     scopes,
		cacheDir:   cacheDir,
		callback:   callbackAddr,
		callbackPA: callbackPath,
		client:     &http.Client{Timeout: 20 * time.Second},
		now:        time.Now,
		pending:    make(map[string]*feishuOAuthPending),
	}
}

func stringOption(opts map[string]any, key string) string {
	if opts == nil {
		return ""
	}
	v, _ := opts[key].(string)
	return strings.TrimSpace(v)
}

func expandHome(path, home string) string {
	if home == "" {
		return path
	}
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}
	return path
}

func (m *feishuUserOAuth) Start() {
	if m == nil || strings.TrimSpace(m.callback) == "" {
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc(m.callbackPA, m.handleHTTPCallback)
	srv := &http.Server{Addr: m.callback, Handler: mux}
	m.mu.Lock()
	m.server = srv
	m.mu.Unlock()
	go func() {
		slog.Info("feishu: lark-cli oauth callback server started",
			"addr", m.callback, "path", m.callbackPA)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("feishu: lark-cli oauth callback server failed", "error", err)
		}
	}()
}

func (m *feishuUserOAuth) Stop() {
	if m == nil {
		return
	}
	m.mu.Lock()
	srv := m.server
	m.server = nil
	m.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

func (m *feishuUserOAuth) authorizeURL(state, scopes string) string {
	base := "https://accounts.feishu.cn/open-apis/authen/v1/authorize"
	if strings.Contains(strings.ToLower(m.domain), "larksuite.com") {
		base = "https://accounts.larksuite.com/open-apis/authen/v1/authorize"
	}
	q := url.Values{}
	q.Set("client_id", m.appID)
	q.Set("redirect_uri", m.redirect)
	q.Set("response_type", "code")
	q.Set("scope", scopes)
	q.Set("state", state)
	return base + "?" + q.Encode()
}

func (m *feishuUserOAuth) tokenEndpoint() string {
	base := m.domain
	if base == "" {
		base = "https://open.feishu.cn"
	}
	return base + "/open-apis/authen/v2/oauth/token"
}

func (m *feishuUserOAuth) cachePath(openID string) string {
	name := sanitizeOAuthName(openID)
	if name == "" {
		name = "user"
	}
	return filepath.Join(m.cacheDir, name+".json")
}

func sanitizeOAuthName(openID string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(openID) {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

func (m *feishuUserOAuth) loadToken(openID string) (feishuUserOAuthToken, bool) {
	data, err := os.ReadFile(m.cachePath(openID))
	if err != nil {
		return feishuUserOAuthToken{}, false
	}
	var tok feishuUserOAuthToken
	if json.Unmarshal(data, &tok) != nil || strings.TrimSpace(tok.AccessToken) == "" {
		return feishuUserOAuthToken{}, false
	}
	return tok, true
}

func (m *feishuUserOAuth) storeToken(tok feishuUserOAuthToken) error {
	if strings.TrimSpace(tok.OpenID) == "" || strings.TrimSpace(tok.AccessToken) == "" {
		return errors.New("feishu: oauth token is missing open_id or access_token")
	}
	if err := os.MkdirAll(m.cacheDir, 0o700); err != nil {
		return fmt.Errorf("feishu: create oauth cache dir: %w", err)
	}
	_ = os.Chmod(m.cacheDir, 0o700)
	tok.UpdatedAt = m.now().UTC()
	payload, err := json.MarshalIndent(tok, "", "  ")
	if err != nil {
		return fmt.Errorf("feishu: encode oauth cache: %w", err)
	}
	payload = append(payload, '\n')
	path := m.cachePath(tok.OpenID)
	tmp, err := os.CreateTemp(m.cacheDir, ".oauth-*.tmp")
	if err != nil {
		return fmt.Errorf("feishu: write oauth cache: %w", err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("feishu: secure oauth cache: %w", err)
	}
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("feishu: write oauth cache: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("feishu: close oauth cache: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("feishu: replace oauth cache: %w", err)
	}
	return nil
}

func (m *feishuUserOAuth) EnsureToken(ctx context.Context, openID string, requireAuth bool, notify func(core.MsgKey, ...interface{})) (string, error) {
	openID = strings.TrimSpace(openID)
	if openID == "" {
		return "", nil
	}
	if tok, ok := m.loadToken(openID); ok {
		if m.now().Add(larkOAuthRefreshSkew).Before(tok.ExpiresAt) {
			return tok.AccessToken, nil
		}
		if tok.RefreshToken != "" && (tok.RefreshExpiresAt.IsZero() || m.now().Before(tok.RefreshExpiresAt)) {
			refreshed, err := m.refresh(ctx, tok)
			if err == nil {
				if err := m.storeToken(refreshed); err != nil {
					slog.Warn("feishu: cannot persist refreshed lark-cli user token", "open_id", openID, "error", err)
				}
				return refreshed.AccessToken, nil
			}
			slog.Warn("feishu: lark-cli user token refresh failed", "open_id", openID, "error", err)
		}
	}
	if !requireAuth {
		return "", nil
	}
	return m.startOAuth(ctx, openID, notify)
}

func (m *feishuUserOAuth) startOAuth(ctx context.Context, openID string, notify func(core.MsgKey, ...interface{})) (string, error) {
	state, err := randomState()
	if err != nil {
		return "", err
	}
	pending := &feishuOAuthPending{result: make(chan feishuOAuthResult, 1)}
	m.mu.Lock()
	if m.pending == nil {
		m.pending = make(map[string]*feishuOAuthPending)
	}
	m.pending[state] = pending
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.pending, state)
		m.mu.Unlock()
	}()

	authURL := m.authorizeURL(state, m.resolveScopes(ctx))
	if notify != nil {
		notify(core.MsgLarkCLIOAuthRequired, authURL)
	}
	slog.Info("feishu: lark-cli oauth authorization link sent", "open_id", openID)
	deadline := time.NewTimer(larkOAuthTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case res := <-pending.result:
			if res.err != "" {
				return "", fmt.Errorf("feishu: oauth denied: %s", res.err)
			}
			if res.code == "" {
				return "", errors.New("feishu: oauth callback missing code")
			}
			tok, err := m.exchangeCode(ctx, openID, res.code)
			if err != nil {
				return "", err
			}
			if err := m.storeToken(tok); err != nil {
				return "", err
			}
			slog.Info("feishu: lark-cli oauth token cached from callback", "open_id", openID)
			return tok.AccessToken, nil
		case <-ticker.C:
			// The callback may have been completed by another process or a
			// manually updated cache file. Pick it up without requiring the
			// original callback channel to still be alive.
			if tok, ok := m.loadToken(openID); ok && m.now().Add(larkOAuthRefreshSkew).Before(tok.ExpiresAt) {
				slog.Info("feishu: lark-cli oauth token observed in local cache", "open_id", openID)
				return tok.AccessToken, nil
			}
		case <-ctx.Done():
			return "", ctx.Err()
		case <-deadline.C:
			return "", errors.New("feishu: oauth authorization timed out")
		}
	}
}

func (m *feishuUserOAuth) resolveScopes(ctx context.Context) string {
	if s := strings.TrimSpace(m.scopes); s != "" && !strings.EqualFold(s, "all") {
		return s
	}
	m.scopeMu.Lock()
	if m.resolvedScopes != "" {
		s := m.resolvedScopes
		m.scopeMu.Unlock()
		return s
	}
	m.scopeMu.Unlock()
	scopes := m.fetchAppDocumentScopes(ctx)
	if scopes == "" {
		scopes = defaultLarkOAuthScopes
	}
	m.scopeMu.Lock()
	m.resolvedScopes = scopes
	m.scopeMu.Unlock()
	return scopes
}

func (m *feishuUserOAuth) fetchAppDocumentScopes(ctx context.Context) string {
	token, err := m.tenantAccessToken(ctx)
	if err != nil {
		slog.Debug("feishu: cannot query app document scopes; using built-in document scope set",
			"error", err)
		return ""
	}
	endpoint := strings.TrimRight(m.domain, "/") + "/open-apis/application/v6/applications/" + url.PathEscape(m.appID) + "?lang=zh_cn"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := m.client.Do(req)
	if err != nil {
		slog.Debug("feishu: query app document scopes failed", "error", err)
		return ""
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		Code int `json:"code"`
		Data struct {
			App struct {
				Scopes []struct {
					Scope string `json:"scope"`
				} `json:"scopes"`
			} `json:"app"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &out) != nil || resp.StatusCode >= 400 || out.Code != 0 {
		slog.Debug("feishu: app document scope query rejected; using built-in document scope set",
			"status", resp.StatusCode, "code", out.Code)
		return ""
	}
	seen := make(map[string]struct{})
	var scopes []string
	for _, item := range out.Data.App.Scopes {
		scope := strings.TrimSpace(item.Scope)
		if scope == "" || !isDocumentScope(scope) {
			continue
		}
		if _, ok := seen[scope]; ok {
			continue
		}
		seen[scope] = struct{}{}
		scopes = append(scopes, scope)
	}
	sort.Strings(scopes)
	return strings.Join(scopes, " ")
}

func isDocumentScope(scope string) bool {
	s := strings.ToLower(strings.TrimSpace(scope))
	if s == "offline_access" || s == "auth:user.id:read" {
		return true
	}
	for _, prefix := range []string{"docx:", "docs:", "drive:", "wiki:", "space:", "search:docs", "bitable:", "sheets:", "slides:", "board:", "base:"} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

func (m *feishuUserOAuth) tenantAccessToken(ctx context.Context) (string, error) {
	payload, _ := json.Marshal(map[string]string{
		"app_id":     m.appID,
		"app_secret": m.appSecret,
	})
	endpoint := strings.TrimRight(m.domain, "/") + "/open-apis/auth/v3/tenant_access_token/internal"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := m.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		Code              int    `json:"code"`
		Msg               string `json:"msg"`
		TenantAccessToken string `json:"tenant_access_token"`
	}
	if json.Unmarshal(raw, &out) != nil || out.Code != 0 || out.TenantAccessToken == "" {
		return "", fmt.Errorf("tenant token request failed (HTTP %d): %s", resp.StatusCode, out.Msg)
	}
	return out.TenantAccessToken, nil
}

func (m *feishuUserOAuth) exchangeCode(ctx context.Context, openID, code string) (feishuUserOAuthToken, error) {
	resp, err := m.requestToken(ctx, map[string]any{
		"grant_type":    "authorization_code",
		"client_id":     m.appID,
		"client_secret": m.appSecret,
		"code":          code,
		"redirect_uri":  m.redirect,
	})
	if err != nil {
		return feishuUserOAuthToken{}, err
	}
	now := m.now()
	tok := feishuUserOAuthToken{
		OpenID:       openID,
		AccessToken:  resp.AccessToken,
		RefreshToken: resp.RefreshToken,
		Scope:        resp.Scope,
		ExpiresAt:    now.Add(time.Duration(resp.ExpiresIn) * time.Second),
	}
	if resp.RefreshTokenExpiresIn > 0 {
		tok.RefreshExpiresAt = now.Add(time.Duration(resp.RefreshTokenExpiresIn) * time.Second)
	}
	return tok, nil
}

func (m *feishuUserOAuth) refresh(ctx context.Context, old feishuUserOAuthToken) (feishuUserOAuthToken, error) {
	resp, err := m.requestToken(ctx, map[string]any{
		"grant_type":    "refresh_token",
		"client_id":     m.appID,
		"client_secret": m.appSecret,
		"refresh_token": old.RefreshToken,
	})
	if err != nil {
		return feishuUserOAuthToken{}, err
	}
	now := m.now()
	tok := old
	tok.AccessToken = resp.AccessToken
	if resp.RefreshToken != "" {
		tok.RefreshToken = resp.RefreshToken
	}
	if resp.Scope != "" {
		tok.Scope = resp.Scope
	}
	tok.ExpiresAt = now.Add(time.Duration(resp.ExpiresIn) * time.Second)
	if resp.RefreshTokenExpiresIn > 0 {
		tok.RefreshExpiresAt = now.Add(time.Duration(resp.RefreshTokenExpiresIn) * time.Second)
	}
	return tok, nil
}

type feishuTokenResponse struct {
	Code                  int    `json:"code"`
	Msg                   string `json:"msg"`
	Error                 string `json:"error"`
	ErrorDescription      string `json:"error_description"`
	AccessToken           string `json:"access_token"`
	RefreshToken          string `json:"refresh_token"`
	ExpiresIn             int64  `json:"expires_in"`
	RefreshTokenExpiresIn int64  `json:"refresh_token_expires_in"`
	Scope                 string `json:"scope"`
}

func (m *feishuUserOAuth) requestToken(ctx context.Context, payload map[string]any) (feishuTokenResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return feishuTokenResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.tokenEndpoint(), bytes.NewReader(body))
	if err != nil {
		return feishuTokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := m.client.Do(req)
	if err != nil {
		return feishuTokenResponse{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out feishuTokenResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return feishuTokenResponse{}, fmt.Errorf("feishu: oauth token response (HTTP %d): %s", resp.StatusCode, truncateOAuthBody(raw))
	}
	if resp.StatusCode >= 400 || out.Code != 0 || out.Error != "" || out.AccessToken == "" {
		msg := out.Msg
		if msg == "" {
			msg = out.ErrorDescription
		}
		if msg == "" {
			msg = out.Error
		}
		if msg == "" {
			msg = truncateOAuthBody(raw)
		}
		return feishuTokenResponse{}, fmt.Errorf("feishu: oauth token request failed (HTTP %d): %s", resp.StatusCode, msg)
	}
	return out, nil
}

func truncateOAuthBody(raw []byte) string {
	text := strings.TrimSpace(string(raw))
	if len(text) > 300 {
		text = text[:300]
	}
	return text
}

func randomState() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("feishu: generate oauth state: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func (m *feishuUserOAuth) deliver(state, code, errText string) bool {
	m.mu.Lock()
	pending := m.pending[state]
	if pending != nil {
		delete(m.pending, state)
	}
	m.mu.Unlock()
	if pending == nil {
		return false
	}
	select {
	case pending.result <- feishuOAuthResult{code: code, err: errText}:
	default:
	}
	return true
}

func (m *feishuUserOAuth) handleHTTPCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	state := q.Get("state")
	code := q.Get("code")
	errText := q.Get("error")
	if errText == "" {
		errText = q.Get("error_description")
	}
	if m.deliver(state, code, errText) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><body><h3>Feishu authorization completed. You can return to the chat.</h3></body></html>"))
		return
	}
	http.Error(w, "invalid or expired oauth state", http.StatusBadRequest)
}

func (p *Platform) userOAuthCallback(msg *core.Message) bool {
	if p.userOAuth == nil || msg == nil {
		return false
	}
	for _, raw := range regexp.MustCompile(`https?://[^\s<>"']+`).FindAllString(msg.Content, -1) {
		u, err := url.Parse(strings.TrimRight(raw, ".,;)"))
		if err != nil {
			continue
		}
		q := u.Query()
		state := q.Get("state")
		code := q.Get("code")
		errText := q.Get("error")
		if errText == "" {
			errText = q.Get("error_description")
		}
		if state == "" || (code == "" && errText == "") {
			continue
		}
		if p.userOAuth.deliver(state, code, errText) {
			return true
		}
	}
	return false
}

// RequiresUserAuthorization implements core.SessionUserAuthDetector.
func (p *Platform) RequiresUserAuthorization(msg *core.Message) bool {
	if p.userOAuth == nil || msg == nil {
		return false
	}
	if feishuDocumentLinkRe.MatchString(msg.Content) {
		return true
	}
	// Users often ask to read or write "飞书文档" without pasting a URL. Treat
	// those document-related requests as needing the user's own Feishu
	// permission as well.
	lower := strings.ToLower(msg.Content)
	for _, keyword := range []string{
		"飞书文档", "飞书云文档", "飞书表格", "飞书多维表格", "飞书知识库",
		"飞书 wiki", "飞书wiki", "lark 文档", "lark文档", "lark doc", "lark docs",
		"docx",
	} {
		if strings.Contains(lower, keyword) {
			return true
		}
	}
	return false
}

// EnsureUserTokenEnv implements core.SessionUserTokenProvider.
func (p *Platform) EnsureUserTokenEnv(ctx context.Context, user core.SessionUserContext, requireAuth bool, notify func(core.MsgKey, ...interface{})) ([]string, error) {
	if p.userOAuth == nil || strings.TrimSpace(user.UserID) == "" {
		return nil, nil
	}
	token, err := p.userOAuth.EnsureToken(ctx, user.UserID, requireAuth, notify)
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, nil
	}
	return []string{"LARKSUITE_CLI_USER_ACCESS_TOKEN=" + token}, nil
}

// HandleUserOAuthCallback implements core.UserOAuthCallbackHandler.
func (p *Platform) HandleUserOAuthCallback(msg *core.Message) bool {
	return p.userOAuthCallback(msg)
}
