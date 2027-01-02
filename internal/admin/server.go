// Package admin implements the management HTTP API and serves the embedded SPA.
package admin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dynesshely/bot-harness/internal/affect"
	"github.com/dynesshely/bot-harness/internal/ai"
	"github.com/dynesshely/bot-harness/internal/bus"
	"github.com/dynesshely/bot-harness/internal/config"
	"github.com/dynesshely/bot-harness/internal/core"
	"github.com/dynesshely/bot-harness/internal/logging"
	"github.com/dynesshely/bot-harness/internal/media"
	"github.com/dynesshely/bot-harness/internal/qq"
	"github.com/dynesshely/bot-harness/internal/settings"
	"github.com/dynesshely/bot-harness/internal/store"
	"github.com/dynesshely/bot-harness/internal/webhook"
	"github.com/dynesshely/bot-harness/web"
)

const (
	sessionCookie = "botharness_admin"
	// refreshCookie is the long-lived, rotating HttpOnly token. The access
	// cookie above is short-lived and signed with the current admin token.
	refreshCookie     = "botharness_admin_refresh"
	defaultAccessTTL  = 15 * time.Minute
	defaultRefreshTTL = 30 * 24 * time.Hour
)

// Deps are the collaborators the admin API reads from and drives.
type Deps struct {
	Config     *config.Config
	Settings   *settings.Manager
	Store      *store.Store
	Dispatcher *core.Dispatcher
	AI         *ai.Client
	QQ         *qq.Client
	Tokens     *qq.TokenManager
	WS         *qq.WSClient
	Webhook    *webhook.Receiver
	Bus        *bus.Bus
	Logger     *slog.Logger
	LogRing    *logging.Ring
	Media      *media.Bundle
	StartedAt  time.Time
	// Affect is the mood service behind /api/affect. It is optional: the rest of
	// the panel works without it, and the affect endpoints answer 503 when it is
	// absent (feature built but not wired).
	Affect *affect.Service
}

// Server is the admin HTTP surface.
type Server struct {
	deps   Deps
	mux    *http.ServeMux
	models *modelCache
	// loginLimiter throttles wrong-token attempts per peer address.
	loginLimiter *loginLimiter
	// now / TTLs are injectable for deterministic auth tests.
	now        func() time.Time
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// New builds the admin server and its routing table.
//
// It deliberately caches no session value: the cookie is derived from the
// current admin token on every login request, so rotating the token takes
// effect immediately instead of handing out the value from process start.
func New(deps Deps) *Server {
	s := &Server{
		deps:         deps,
		mux:          http.NewServeMux(),
		models:       newModelCache(5 * time.Minute),
		loginLimiter: newLoginLimiter(),
		now:          time.Now,
		accessTTL:    defaultAccessTTL,
		refreshTTL:   defaultRefreshTTL,
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.securityHeaders(s.mux) }

func (s *Server) routes() {
	// Public endpoints.
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	s.mux.HandleFunc("POST /api/auth/refresh", s.handleRefresh)
	s.mux.HandleFunc("GET /api/auth/me", s.handleMe)

	// Authenticated endpoints.
	s.mux.HandleFunc("GET /api/status", s.require(PermStatusRead, s.handleStatus))
	s.mux.HandleFunc("GET /api/groups/mergeable", s.require(PermGroupsRead, s.handleMergeableGroups))
	s.mux.HandleFunc("POST /api/groups/{group_openid}/conversations/merge", s.require(PermGroupsWrite, s.handleMergeGroupConversations))
	s.mux.HandleFunc("GET /api/config", s.require(PermConfigRead, s.handleGetConfig))
	s.mux.HandleFunc("PUT /api/config", s.require(PermConfigWrite, s.handlePutConfig))
	s.mux.HandleFunc("GET /api/policies", s.require(PermConfigRead, s.handleGetPolicies))
	s.mux.HandleFunc("PUT /api/policies", s.require(PermConfigWrite, s.handlePutPolicies))
	s.mux.HandleFunc("GET /api/conversations", s.require(PermConversationsRead, s.handleListConversations))
	s.mux.HandleFunc("DELETE /api/conversations", s.require(PermConversationsDelete, s.handleClearConversations))
	s.mux.HandleFunc("GET /api/conversations/{id}", s.require(PermConversationsRead, s.handleGetConversation))
	s.mux.HandleFunc("DELETE /api/conversations/{id}", s.require(PermConversationsDelete, s.handleDeleteConversation))
	s.mux.HandleFunc("POST /api/conversations/{id}/enabled", s.require(PermConversationsWrite, s.handleSetConversationEnabled))
	s.mux.HandleFunc("POST /api/conversations/{id}/messages", s.require(PermMessagesSend, s.handleSendConversationMessage))
	s.mux.HandleFunc("POST /api/conversations/{id}/quote-reply", s.require(PermConversationsWrite, s.handleSetQuoteReply))
	s.mux.HandleFunc("GET /api/messages", s.require(PermMessagesRead, s.handleListMessages))
	s.mux.HandleFunc("GET /api/logs", s.require(PermLogsRead, s.handleListLogs))
	s.mux.HandleFunc("GET /api/tool-calls", s.require(PermLogsRead, s.handleListToolCalls))
	s.mux.HandleFunc("GET /api/proactive", s.require(PermConversationsRead, s.handleListProactive))
	s.mux.HandleFunc("GET /api/tasks", s.require(PermTasksRead, s.handleListTasks))
	s.mux.HandleFunc("DELETE /api/tasks/{id}", s.require(PermTasksWrite, s.handleCancelTask))
	s.mux.HandleFunc("GET /api/affect/packs", s.require(PermAffectRead, s.handleAffectPacks))
	s.mux.HandleFunc("GET /api/affect/conversations", s.require(PermAffectRead, s.handleAffectConversations))
	s.mux.HandleFunc("GET /api/affect/state", s.require(PermAffectRead, s.handleAffectState))
	s.mux.HandleFunc("GET /api/affect/history", s.require(PermAffectRead, s.handleAffectHistory))
	s.mux.HandleFunc("GET /api/affect/events", s.require(PermAffectRead, s.handleAffectEvents))
	s.mux.HandleFunc("POST /api/affect/pause", s.require(PermAffectWrite, s.handleAffectPause))
	s.mux.HandleFunc("POST /api/affect/resume", s.require(PermAffectWrite, s.handleAffectResume))
	s.mux.HandleFunc("POST /api/affect/preset", s.require(PermAffectWrite, s.handleAffectPreset))
	s.mux.HandleFunc("POST /api/affect/reset", s.require(PermAffectWrite, s.handleAffectReset))
	s.mux.HandleFunc("GET /api/join/decisions", s.require(PermJoinRead, s.handleJoinDecisions))
	s.mux.HandleFunc("GET /api/join/topics", s.require(PermJoinRead, s.handleJoinTopics))
	s.mux.HandleFunc("GET /api/commitments", s.require(PermCommitmentsRead, s.handleListCommitments))
	s.mux.HandleFunc("DELETE /api/commitments/{id}", s.require(PermCommitmentsWrite, s.handleCancelCommitment))
	s.mux.HandleFunc("GET /api/expressions", s.require(PermExpressionsRead, s.handleListExpressions))
	s.mux.HandleFunc("POST /api/expressions", s.require(PermExpressionsWrite, s.handleAddExpression))
	s.mux.HandleFunc("POST /api/expressions/{id}/enabled", s.require(PermExpressionsWrite, s.handleSetExpressionEnabled))
	s.mux.HandleFunc("POST /api/expressions/{id}/reinforce", s.require(PermExpressionsWrite, s.handleReinforceExpression))
	s.mux.HandleFunc("DELETE /api/expressions/{id}", s.require(PermExpressionsWrite, s.handleDeleteExpression))
	s.mux.HandleFunc("GET /api/memories", s.require(PermMemoriesRead, s.handleListMemories))
	s.mux.HandleFunc("POST /api/memories", s.require(PermMemoriesWrite, s.handleAddMemory))
	s.mux.HandleFunc("DELETE /api/memories/{id}", s.require(PermMemoriesWrite, s.handleDeleteMemory))
	s.mux.HandleFunc("DELETE /api/memories", s.require(PermMemoriesWrite, s.handleDeleteMemory))
	s.mux.HandleFunc("GET /api/models", s.require(PermStatusRead, s.handleListModels))
	s.mux.HandleFunc("GET /api/media/{id}", s.require(PermMediaRead, s.handleGetMedia))
	s.mux.HandleFunc("GET /api/groups/names", s.require(PermGroupsRead, s.handleGroupNames))
	s.mux.HandleFunc("GET /api/groups/{group_openid}/state", s.require(PermGroupsRead, s.handleGroupState))
	s.mux.HandleFunc("GET /api/stats", s.require(PermStatusRead, s.handleStats))
	s.mux.HandleFunc("GET /api/usage", s.require(PermStatusRead, s.handleUsage))
	s.mux.HandleFunc("GET /api/events/stream", s.require(PermStatusRead, s.handleEventStream))
	s.mux.HandleFunc("POST /api/actions/reconnect", s.require(PermActionsWrite, s.handleReconnect))
	s.mux.HandleFunc("POST /api/actions/reload-token", s.require(PermActionsWrite, s.handleReloadToken))
	s.mux.HandleFunc("POST /api/actions/sync-commands", s.require(PermActionsWrite, s.handleSyncCommands))
	s.mux.HandleFunc("POST /api/actions/reset-config", s.require(PermActionsWrite, s.handleResetConfig))
	s.mux.HandleFunc("POST /api/actions/test-ai", s.require(PermActionsWrite, s.handleTestAI))
	s.mux.HandleFunc("POST /api/actions/test-send", s.require(PermActionsWrite, s.handleTestSend))

	// RBAC / audit management (owner-level unless noted).
	s.mux.HandleFunc("GET /api/audit", s.require(PermAuditRead, s.handleListAudit))
	s.mux.HandleFunc("GET /api/compliance/export", s.require(PermDataExport, s.handleComplianceExport))
	s.mux.HandleFunc("POST /api/compliance/delete", s.require(PermDataDelete, s.handleComplianceDelete))
	s.mux.HandleFunc("GET /api/admins", s.require(PermAdminsManage, s.handleListAdmins))
	s.mux.HandleFunc("POST /api/admins", s.require(PermAdminsManage, s.handleCreateAdmin))
	s.mux.HandleFunc("PATCH /api/admins/{id}", s.require(PermAdminsManage, s.handleUpdateAdmin))
	s.mux.HandleFunc("DELETE /api/admins/{id}", s.require(PermAdminsManage, s.handleDeleteAdmin))
	s.mux.HandleFunc("GET /api/tokens", s.require(PermAdminsManage, s.handleListTokens))
	s.mux.HandleFunc("POST /api/tokens", s.require(PermAdminsManage, s.handleCreateToken))
	s.mux.HandleFunc("DELETE /api/tokens/{id}", s.require(PermAdminsManage, s.handleRevokeToken))

	// Unknown API routes must not fall through to the SPA.
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "unknown API endpoint")
	})

	// Everything else is the single-page admin app.
	s.mux.Handle("/", webui.Handler())
}

// --- authentication ---

// adminToken reads the current token from settings: changing it in the panel
// takes effect immediately and invalidates every existing session.
//
// It is trimmed because an empty token must behave as "no credential", never as
// "match an empty password": hmac.Equal("", "") is true, so callers go through
// tokenEqual which rejects empties before comparing.
func (s *Server) adminToken() string {
	return strings.TrimSpace(s.deps.Settings.Effective().AdminToken)
}

func (s *Server) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Server) accessTTLValue() time.Duration {
	if s.accessTTL > 0 {
		return s.accessTTL
	}
	return defaultAccessTTL
}

func (s *Server) refreshTTLValue() time.Duration {
	if s.refreshTTL > 0 {
		return s.refreshTTL
	}
	return defaultRefreshTTL
}

func (s *Server) adminTokenHash() string {
	token := s.adminToken()
	if token == "" {
		return ""
	}
	return store.AdminTokenHash(token)
}

// randomURLToken returns a URL-safe opaque token; refresh tokens are random
// 32-byte values, only their SHA-256 hash is persisted.
func randomURLToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// signAccess signs an already-issued session id with the current admin token.
// Rotating the admin token therefore invalidates every outstanding access cookie.
func (s *Server) signAccess(sessionID string, expires time.Time) string {
	token := s.adminToken()
	if token == "" || strings.TrimSpace(sessionID) == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("bot-harness-admin-access-v2\n" + sessionID + "\n" + strconv.FormatInt(expires.Unix(), 10)))
	return sessionID + "." + strconv.FormatInt(expires.Unix(), 10) + "." + hex.EncodeToString(mac.Sum(nil))
}

// parseAccess verifies the access cookie signature and expiry, returning the
// session id. The signature commits to the current admin token.
func (s *Server) parseAccess(value string) (string, bool) {
	parts := strings.Split(strings.TrimSpace(value), ".")
	if len(parts) != 3 || parts[0] == "" {
		return "", false
	}
	token := s.adminToken()
	if token == "" {
		return "", false
	}
	expUnix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "", false
	}
	if !s.clock().Before(time.Unix(expUnix, 0)) {
		return "", false
	}
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("bot-harness-admin-access-v2\n" + parts[0] + "\n" + parts[1]))
	want := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[2]), []byte(want)) {
		return "", false
	}
	return parts[0], true
}

func (s *Server) setAuthCookies(w http.ResponseWriter, r *http.Request, sessionID, refreshToken string) {
	now := s.clock()
	secure := requestIsHTTPS(r)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    s.signAccess(sessionID, now.Add(s.accessTTLValue())),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		MaxAge:   int(s.accessTTLValue().Seconds()),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookie,
		Value:    refreshToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		MaxAge:   int(s.refreshTTLValue().Seconds()),
	})
}

func (s *Server) clearAuthCookies(w http.ResponseWriter, r *http.Request) {
	secure := requestIsHTTPS(r)
	for _, name := range []string{sessionCookie, refreshCookie} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   secure,
			MaxAge:   -1,
		})
	}
}

func (s *Server) authenticated(r *http.Request) bool {
	_, ok := s.principalFromRequest(r)
	return ok
}

// refreshSession validates the refresh cookie and rotates it, issuing a new
// short-lived access cookie. A rotated-away refresh token is immediately invalid.
func (s *Server) refreshSession(w http.ResponseWriter, r *http.Request) (*store.AdminSession, bool, error) {
	if s.deps.Store == nil {
		return nil, false, nil
	}
	c, err := r.Cookie(refreshCookie)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return nil, false, nil
	}
	oldHash := store.AdminTokenHash(c.Value)
	session, err := s.deps.Store.AdminSessionByRefreshHash(r.Context(), oldHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if session.Revoked || session.AdminTokenHash == "" {
		return nil, false, nil
	}
	if !hmac.Equal([]byte(session.AdminTokenHash), []byte(s.adminTokenHash())) {
		return nil, false, nil
	}
	exp, err := time.Parse(time.RFC3339, session.ExpiresAt)
	if err != nil || !s.clock().Before(exp) {
		return nil, false, nil
	}
	newRefresh, err := randomURLToken(32)
	if err != nil {
		return nil, false, err
	}
	now := s.clock()
	rotated, err := s.deps.Store.RotateAdminSession(r.Context(), session.ID, oldHash,
		store.AdminTokenHash(newRefresh), now.Add(s.refreshTTLValue()).Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		return nil, false, err
	}
	if !rotated {
		return nil, false, nil
	}
	s.setAuthCookies(w, r, session.ID, newRefresh)
	return session, true, nil
}

// tokenEqual reports whether the provided credential is the configured token.
//
// Empty values are rejected explicitly: after a settings reset the stored token
// used to become "", and hmac.Equal("", "") then authenticated an empty bearer
// token / empty login form. A trim mismatch is not a permission.
func (s *Server) tokenEqual(token string) bool {
	token = strings.TrimSpace(token)
	want := s.adminToken()
	if token == "" || want == "" {
		return false
	}
	return hmac.Equal([]byte(token), []byte(want))
}

func (s *Server) protected(h http.HandlerFunc) http.HandlerFunc {
	return s.require("", h)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := loginClientIP(r)
	if !s.loginLimiter.allow(ip) {
		w.Header().Set("Retry-After", strconv.Itoa(int(loginFailureWindow.Seconds())))
		writeError(w, http.StatusTooManyRequests, "too_many_attempts",
			"登录失败次数过多，请稍后再试")
		return
	}
	var body struct {
		Token    string `json:"token"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	token := s.adminToken()
	if token == "" {
		s.deps.Logger.Warn("admin login refused: no admin token configured", "component", "admin", "remote", r.RemoteAddr)
		writeError(w, http.StatusUnauthorized, "invalid_token", "后台口令尚未配置，无法登录")
		return
	}
	reject := func(code, message string, p Principal) {
		s.loginLimiter.fail(ip)
		s.recordAdminAudit(r, p, http.StatusUnauthorized, "login failed")
		s.deps.Logger.Warn("admin login rejected", "component", "admin", "remote", r.RemoteAddr)
		writeError(w, http.StatusUnauthorized, code, message)
	}
	now := s.clock()
	var (
		principal Principal
		user      *store.AdminUser
	)
	switch {
	case strings.TrimSpace(body.Username) != "" || body.Password != "":
		if s.deps.Store == nil {
			reject("invalid_credentials", "用户名或密码不正确", Principal{})
			return
		}
		u, err := s.deps.Store.AdminUserByUsername(r.Context(), strings.TrimSpace(body.Username))
		if err != nil || u == nil || u.Disabled || !verifyAdminPassword(u.PasswordHash, body.Password) {
			reject("invalid_credentials", "用户名或密码不正确", Principal{})
			return
		}
		name := u.Username
		if strings.TrimSpace(u.DisplayName) != "" {
			name = u.DisplayName
		}
		principal = Principal{Kind: "user", ID: u.ID, Name: name, Role: u.Role}
		user = u
	case strings.TrimSpace(body.Token) != "":
		raw := strings.TrimSpace(body.Token)
		if s.tokenEqual(raw) {
			principal = Principal{Kind: "bootstrap", ID: "bootstrap", Name: "admin", Role: RoleOwner}
		} else if s.deps.Store != nil && strings.HasPrefix(raw, "bh_") {
			t, err := s.deps.Store.AdminAPITokenByHash(r.Context(), store.AdminTokenHash(raw))
			if err == nil && t != nil && !t.Revoked && !tokenExpired(t.ExpiresAt, now) {
				principal = Principal{Kind: "api_token", ID: t.ID, Name: t.Name, Role: t.Role, Scopes: parseScopes(t.Scopes), TokenID: t.ID}
				_ = s.deps.Store.TouchAdminAPIToken(r.Context(), t.ID, now.Format(time.RFC3339))
			}
		}
		if principal.Kind == "" {
			reject("invalid_token", "Admin Token 不正确", Principal{})
			return
		}
	default:
		reject("invalid_token", "Admin Token 不正确", Principal{})
		return
	}
	s.loginLimiter.reset(ip)
	if user != nil {
		_ = s.deps.Store.TouchAdminUserLogin(r.Context(), user.ID, now.Format(time.RFC3339))
	}
	sessionID, err := randomURLToken(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "session_error", "无法创建会话")
		return
	}
	refreshToken, err := randomURLToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "session_error", "无法创建会话")
		return
	}
	if err := s.deps.Store.CreateAdminSession(r.Context(), store.AdminSessionInput{
		ID:             sessionID,
		RefreshHash:    store.AdminTokenHash(refreshToken),
		AdminTokenHash: store.AdminTokenHash(token),
		CreatedAt:      now.Format(time.RFC3339),
		ExpiresAt:      now.Add(s.refreshTTLValue()).Format(time.RFC3339),
		LastUsedAt:     now.Format(time.RFC3339),
		PrincipalKind:  principal.Kind,
		PrincipalID:    principal.ID,
		Username:       principal.Name,
	}); err != nil {
		s.deps.Logger.Warn("admin login session create failed", "component", "admin", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "session_error", "无法创建会话")
		return
	}
	s.setAuthCookies(w, r, sessionID, refreshToken)
	s.recordAdminAudit(r, principal, http.StatusOK, "login kind="+principal.Kind)
	writeOK(w, map[string]any{
		"authenticated": true,
		"username":      principal.Name,
		"role":          principal.Role,
		"auth_mode":     principal.Kind,
	})
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	session, ok, err := s.refreshSession(w, r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "session_error", "刷新会话失败")
		return
	}
	if !ok {
		s.clearAuthCookies(w, r)
		writeError(w, http.StatusUnauthorized, "unauthorized", "登录状态已失效，请重新登录")
		return
	}
	p, _ := s.principalFromSession(r.Context(), session)
	writeOK(w, map[string]any{
		"authenticated": true,
		"username":      p.Name,
		"role":          p.Role,
		"auth_mode":     p.Kind,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	p, _ := s.principalFromRequest(r)
	if s.deps.Store != nil {
		if c, err := r.Cookie(refreshCookie); err == nil && strings.TrimSpace(c.Value) != "" {
			if session, err := s.deps.Store.AdminSessionByRefreshHash(r.Context(), store.AdminTokenHash(c.Value)); err == nil {
				_ = s.deps.Store.RevokeAdminSession(r.Context(), session.ID, s.clock().Format(time.RFC3339))
			}
		}
		if c, err := r.Cookie(sessionCookie); err == nil && strings.TrimSpace(c.Value) != "" {
			if sid, ok := s.parseAccess(c.Value); ok {
				_ = s.deps.Store.RevokeAdminSession(r.Context(), sid, s.clock().Format(time.RFC3339))
			}
		}
	}
	if p.Kind != "" {
		s.recordAdminAudit(r, p, http.StatusOK, "logout")
	}
	s.clearAuthCookies(w, r)
	writeOK(w, map[string]any{"authenticated": false})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p, ok := s.principalFromRequest(r)
	if !ok {
		if session, refreshed, _ := s.refreshSession(w, r); refreshed {
			p, ok = s.principalFromSession(r.Context(), session)
		}
	}
	if !ok {
		writeOK(w, map[string]any{
			"authenticated": false,
			"username":      "admin",
			"auth_mode":     "none",
		})
		return
	}
	mode := "token"
	switch p.Kind {
	case "user":
		mode = "password"
	case "api_token":
		mode = "api_token"
	}
	perms := PermissionsForRole(p.Role)
	if len(p.Scopes) > 0 {
		filtered := make([]string, 0, len(perms))
		for _, perm := range perms {
			if p.Scopes["*"] || p.Scopes[perm] {
				filtered = append(filtered, perm)
			}
		}
		perms = filtered
	}
	writeOK(w, map[string]any{
		"authenticated": true,
		"username":      p.Name,
		"role":          p.Role,
		"permissions":   perms,
		"auth_mode":     mode,
	})
}
func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	problems := []string{}
	if missing := s.deps.Settings.Effective().MissingSecrets(); len(missing) > 0 {
		problems = append(problems, "missing credentials: "+strings.Join(missing, ", "))
	}
	if s.deps.Tokens != nil {
		if st := s.deps.Tokens.Status(); !st.Valid && len(problems) == 0 {
			problems = append(problems, "no valid access token yet")
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if len(problems) > 0 {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "degraded", "reason": strings.Join(problems, "; ")})
		return
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
}

// --- helpers ---

type okEnvelope struct {
	OK   bool `json:"ok"`
	Data any  `json:"data"`
}

type errBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errEnvelope struct {
	OK    bool    `json:"ok"`
	Error errBody `json:"error"`
}

func writeOK(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(okEnvelope{OK: true, Data: data})
}

// writeError emits the frozen error envelope.
//
// 5xx codes are historical: handlers use store_error, internal_error,
// upstream_error and unavailable loosely for "the server side failed". They are
// intentionally left as-is — clients branch on the HTTP status and the 4xx
// codes, and renaming them is a contract change, not a cleanup. Do not "fix"
// them piecemeal; a stable taxonomy needs its own decision record.
func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errEnvelope{OK: false, Error: errBody{Code: code, Message: message}})
}

func readJSON(r *http.Request, dst any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func (s *Server) applyLimit() {
	if v := s.deps.Settings.Effective().MaxConcurrentLLM; s.deps.Dispatcher != nil {
		s.deps.Dispatcher.SetLimit(v)
	}
}
