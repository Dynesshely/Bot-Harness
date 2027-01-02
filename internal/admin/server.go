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
	s.mux.HandleFunc("GET /api/status", s.protected(s.handleStatus))
	s.mux.HandleFunc("GET /api/groups/mergeable", s.protected(s.handleMergeableGroups))
	s.mux.HandleFunc("POST /api/groups/{group_openid}/conversations/merge", s.protected(s.handleMergeGroupConversations))
	s.mux.HandleFunc("GET /api/config", s.protected(s.handleGetConfig))
	s.mux.HandleFunc("PUT /api/config", s.protected(s.handlePutConfig))
	s.mux.HandleFunc("GET /api/policies", s.protected(s.handleGetPolicies))
	s.mux.HandleFunc("PUT /api/policies", s.protected(s.handlePutPolicies))
	s.mux.HandleFunc("GET /api/conversations", s.protected(s.handleListConversations))
	s.mux.HandleFunc("DELETE /api/conversations", s.protected(s.handleClearConversations))
	s.mux.HandleFunc("GET /api/conversations/{id}", s.protected(s.handleGetConversation))
	s.mux.HandleFunc("DELETE /api/conversations/{id}", s.protected(s.handleDeleteConversation))
	s.mux.HandleFunc("POST /api/conversations/{id}/enabled", s.protected(s.handleSetConversationEnabled))
	s.mux.HandleFunc("POST /api/conversations/{id}/messages", s.protected(s.handleSendConversationMessage))
	s.mux.HandleFunc("POST /api/conversations/{id}/quote-reply", s.protected(s.handleSetQuoteReply))
	s.mux.HandleFunc("GET /api/messages", s.protected(s.handleListMessages))
	s.mux.HandleFunc("GET /api/logs", s.protected(s.handleListLogs))
	s.mux.HandleFunc("GET /api/tool-calls", s.protected(s.handleListToolCalls))
	s.mux.HandleFunc("GET /api/proactive", s.protected(s.handleListProactive))
	s.mux.HandleFunc("GET /api/tasks", s.protected(s.handleListTasks))
	s.mux.HandleFunc("DELETE /api/tasks/{id}", s.protected(s.handleCancelTask))
	s.mux.HandleFunc("GET /api/affect/packs", s.protected(s.handleAffectPacks))
	s.mux.HandleFunc("GET /api/affect/conversations", s.protected(s.handleAffectConversations))
	s.mux.HandleFunc("GET /api/affect/state", s.protected(s.handleAffectState))
	s.mux.HandleFunc("GET /api/affect/history", s.protected(s.handleAffectHistory))
	s.mux.HandleFunc("GET /api/affect/events", s.protected(s.handleAffectEvents))
	s.mux.HandleFunc("POST /api/affect/pause", s.protected(s.handleAffectPause))
	s.mux.HandleFunc("POST /api/affect/resume", s.protected(s.handleAffectResume))
	s.mux.HandleFunc("POST /api/affect/preset", s.protected(s.handleAffectPreset))
	s.mux.HandleFunc("POST /api/affect/reset", s.protected(s.handleAffectReset))
	s.mux.HandleFunc("GET /api/join/decisions", s.protected(s.handleJoinDecisions))
	s.mux.HandleFunc("GET /api/join/topics", s.protected(s.handleJoinTopics))
	s.mux.HandleFunc("GET /api/commitments", s.protected(s.handleListCommitments))
	s.mux.HandleFunc("DELETE /api/commitments/{id}", s.protected(s.handleCancelCommitment))
	s.mux.HandleFunc("GET /api/expressions", s.protected(s.handleListExpressions))
	s.mux.HandleFunc("POST /api/expressions", s.protected(s.handleAddExpression))
	s.mux.HandleFunc("POST /api/expressions/{id}/enabled", s.protected(s.handleSetExpressionEnabled))
	s.mux.HandleFunc("POST /api/expressions/{id}/reinforce", s.protected(s.handleReinforceExpression))
	s.mux.HandleFunc("DELETE /api/expressions/{id}", s.protected(s.handleDeleteExpression))
	s.mux.HandleFunc("GET /api/memories", s.protected(s.handleListMemories))
	s.mux.HandleFunc("POST /api/memories", s.protected(s.handleAddMemory))
	s.mux.HandleFunc("DELETE /api/memories/{id}", s.protected(s.handleDeleteMemory))
	s.mux.HandleFunc("DELETE /api/memories", s.protected(s.handleDeleteMemory))
	s.mux.HandleFunc("GET /api/models", s.protected(s.handleListModels))
	s.mux.HandleFunc("GET /api/media/{id}", s.protected(s.handleGetMedia))
	s.mux.HandleFunc("GET /api/groups/names", s.protected(s.handleGroupNames))
	s.mux.HandleFunc("GET /api/groups/{group_openid}/state", s.protected(s.handleGroupState))
	s.mux.HandleFunc("GET /api/stats", s.protected(s.handleStats))
	s.mux.HandleFunc("GET /api/usage", s.protected(s.handleUsage))
	s.mux.HandleFunc("GET /api/events/stream", s.protected(s.handleEventStream))
	s.mux.HandleFunc("POST /api/actions/reconnect", s.protected(s.handleReconnect))
	s.mux.HandleFunc("POST /api/actions/reload-token", s.protected(s.handleReloadToken))
	s.mux.HandleFunc("POST /api/actions/sync-commands", s.protected(s.handleSyncCommands))
	s.mux.HandleFunc("POST /api/actions/reset-config", s.protected(s.handleResetConfig))
	s.mux.HandleFunc("POST /api/actions/test-ai", s.protected(s.handleTestAI))
	s.mux.HandleFunc("POST /api/actions/test-send", s.protected(s.handleTestSend))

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
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		if s.tokenEqual(strings.TrimPrefix(h, "Bearer ")) {
			return true
		}
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return false
	}
	sessionID, ok := s.parseAccess(c.Value)
	if !ok || s.deps.Store == nil {
		return false
	}
	session, err := s.deps.Store.AdminSessionByID(r.Context(), sessionID)
	if err != nil || session == nil || session.Revoked {
		return false
	}
	if session.AdminTokenHash == "" || !hmac.Equal([]byte(session.AdminTokenHash), []byte(s.adminTokenHash())) {
		return false
	}
	if exp, err := time.Parse(time.RFC3339, session.ExpiresAt); err != nil || !s.clock().Before(exp) {
		return false
	}
	return true
}

// refreshSession validates the refresh cookie and rotates it, issuing a new
// short-lived access cookie. A rotated-away refresh token is immediately invalid.
func (s *Server) refreshSession(w http.ResponseWriter, r *http.Request) (bool, error) {
	if s.deps.Store == nil {
		return false, nil
	}
	c, err := r.Cookie(refreshCookie)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return false, nil
	}
	oldHash := store.AdminTokenHash(c.Value)
	session, err := s.deps.Store.AdminSessionByRefreshHash(r.Context(), oldHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	if session.Revoked || session.AdminTokenHash == "" {
		return false, nil
	}
	if !hmac.Equal([]byte(session.AdminTokenHash), []byte(s.adminTokenHash())) {
		return false, nil
	}
	exp, err := time.Parse(time.RFC3339, session.ExpiresAt)
	if err != nil || !s.clock().Before(exp) {
		return false, nil
	}
	newRefresh, err := randomURLToken(32)
	if err != nil {
		return false, err
	}
	now := s.clock()
	rotated, err := s.deps.Store.RotateAdminSession(r.Context(), session.ID, oldHash,
		store.AdminTokenHash(newRefresh), now.Add(s.refreshTTLValue()).Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		return false, err
	}
	if !rotated {
		return false, nil
	}
	s.setAuthCookies(w, r, session.ID, newRefresh)
	return true, nil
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
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authenticated(r) {
			if ok, _ := s.refreshSession(w, r); ok {
				h(w, r)
				return
			}
			writeError(w, http.StatusUnauthorized, "unauthorized", "登录状态已失效，请重新登录")
			return
		}
		h(w, r)
	}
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
		Token string `json:"token"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if !s.tokenEqual(strings.TrimSpace(body.Token)) {
		s.loginLimiter.fail(ip)
		s.deps.Logger.Warn("admin login rejected", "component", "admin", "remote", r.RemoteAddr)
		writeError(w, http.StatusUnauthorized, "invalid_token", "Admin Token 不正确")
		return
	}
	s.loginLimiter.reset(ip)
	token := s.adminToken()
	if token == "" {
		s.deps.Logger.Warn("admin login refused: no admin token configured", "component", "admin", "remote", r.RemoteAddr)
		writeError(w, http.StatusUnauthorized, "invalid_token", "后台口令尚未配置，无法登录")
		return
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
	now := s.clock()
	if err := s.deps.Store.CreateAdminSession(r.Context(), store.AdminSessionInput{
		ID:             sessionID,
		RefreshHash:    store.AdminTokenHash(refreshToken),
		AdminTokenHash: store.AdminTokenHash(token),
		CreatedAt:      now.Format(time.RFC3339),
		ExpiresAt:      now.Add(s.refreshTTLValue()).Format(time.RFC3339),
		LastUsedAt:     now.Format(time.RFC3339),
	}); err != nil {
		s.deps.Logger.Warn("admin login session create failed", "component", "admin", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "session_error", "无法创建会话")
		return
	}
	s.setAuthCookies(w, r, sessionID, refreshToken)
	writeOK(w, map[string]any{"authenticated": true})
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	ok, err := s.refreshSession(w, r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "session_error", "刷新会话失败")
		return
	}
	if !ok {
		s.clearAuthCookies(w, r)
		writeError(w, http.StatusUnauthorized, "unauthorized", "登录状态已失效，请重新登录")
		return
	}
	writeOK(w, map[string]any{"authenticated": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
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
	s.clearAuthCookies(w, r)
	writeOK(w, map[string]any{"authenticated": false})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	auth := s.authenticated(r)
	if !auth {
		if ok, _ := s.refreshSession(w, r); ok {
			auth = true
		}
	}
	mode := "none"
	if auth {
		mode = "token"
	}
	writeOK(w, map[string]any{
		"authenticated": auth,
		"username":      "admin",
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
