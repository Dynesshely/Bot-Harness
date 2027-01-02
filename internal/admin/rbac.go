package admin

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dynesshely/bot-harness/internal/store"
)

// Roles in ascending capability order.
const (
	RoleOwner    = "owner"
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleViewer   = "viewer"
)

// Permissions are explicit names checked by require().
const (
	PermStatusRead          = "status.read"
	PermConfigRead          = "config.read"
	PermConfigWrite         = "config.write"
	PermConversationsRead   = "conversations.read"
	PermConversationsWrite  = "conversations.write"
	PermConversationsDelete = "conversations.delete"
	PermMessagesRead        = "messages.read"
	PermMessagesSend        = "messages.send"
	PermLogsRead            = "logs.read"
	PermMemoriesRead        = "memories.read"
	PermMemoriesWrite       = "memories.write"
	PermExpressionsRead     = "expressions.read"
	PermExpressionsWrite    = "expressions.write"
	PermAffectRead          = "affect.read"
	PermAffectWrite         = "affect.write"
	PermJoinRead            = "join.read"
	PermCommitmentsRead     = "commitments.read"
	PermCommitmentsWrite    = "commitments.write"
	PermTasksRead           = "tasks.read"
	PermTasksWrite          = "tasks.write"
	PermGroupsRead          = "groups.read"
	PermGroupsWrite         = "groups.write"
	PermMediaRead           = "media.read"
	PermActionsWrite        = "actions.write"
	PermAuditRead           = "audit.read"
	PermAdminsManage        = "admins.manage"
	PermDataExport          = "data.export"
	PermDataDelete          = "data.delete"
)

var allPermissions = []string{
	PermStatusRead, PermConfigRead, PermConfigWrite,
	PermConversationsRead, PermConversationsWrite, PermConversationsDelete,
	PermMessagesRead, PermMessagesSend, PermLogsRead,
	PermMemoriesRead, PermMemoriesWrite, PermExpressionsRead, PermExpressionsWrite,
	PermAffectRead, PermAffectWrite, PermJoinRead, PermCommitmentsRead, PermCommitmentsWrite,
	PermTasksRead, PermTasksWrite, PermGroupsRead, PermGroupsWrite, PermMediaRead,
	PermActionsWrite, PermAuditRead, PermAdminsManage, PermDataExport, PermDataDelete,
}

var rolePermissions = map[string]map[string]bool{
	RoleViewer: setOf(
		PermStatusRead, PermConfigRead, PermConversationsRead, PermMessagesRead, PermLogsRead,
		PermMemoriesRead, PermExpressionsRead, PermAffectRead, PermJoinRead,
		PermCommitmentsRead, PermTasksRead, PermGroupsRead, PermMediaRead,
	),
	RoleOperator: setOf(
		PermStatusRead, PermConfigRead, PermConversationsRead, PermConversationsWrite,
		PermMessagesRead, PermMessagesSend, PermLogsRead,
		PermMemoriesRead, PermMemoriesWrite, PermExpressionsRead, PermExpressionsWrite,
		PermAffectRead, PermAffectWrite, PermJoinRead, PermCommitmentsRead, PermCommitmentsWrite,
		PermTasksRead, PermTasksWrite, PermGroupsRead, PermGroupsWrite, PermMediaRead,
		PermActionsWrite,
	),
	RoleAdmin: setOf(
		PermStatusRead, PermConfigRead, PermConfigWrite,
		PermConversationsRead, PermConversationsWrite, PermConversationsDelete,
		PermMessagesRead, PermMessagesSend, PermLogsRead,
		PermMemoriesRead, PermMemoriesWrite, PermExpressionsRead, PermExpressionsWrite,
		PermAffectRead, PermAffectWrite, PermJoinRead, PermCommitmentsRead, PermCommitmentsWrite,
		PermTasksRead, PermTasksWrite, PermGroupsRead, PermGroupsWrite, PermMediaRead,
		PermActionsWrite, PermAuditRead, PermDataExport, PermDataDelete,
	),
}

func setOf(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, item := range items {
		m[item] = true
	}
	return m
}

// ValidRole reports whether role is one of the four known roles.
func ValidRole(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleOperator, RoleViewer:
		return true
	}
	return false
}

// RoleHasPermission reports the static role grant; owner is unrestricted.
func RoleHasPermission(role, permission string) bool {
	if role == RoleOwner {
		return true
	}
	return rolePermissions[role][permission]
}

// PermissionsForRole returns the sorted grant list (owner gets all known).
func PermissionsForRole(role string) []string {
	if role == RoleOwner {
		out := append([]string{}, allPermissions...)
		return out
	}
	var out []string
	for _, p := range allPermissions {
		if RoleHasPermission(role, p) {
			out = append(out, p)
		}
	}
	return out
}

// Principal is the authenticated caller of one admin request.
type Principal struct {
	Kind    string
	ID      string
	Name    string
	Role    string
	Scopes  map[string]bool
	TokenID string
}

// Can reports whether the principal has a permission. API-token scopes, when
// present, further restrict the role grant; '*' grants every permission.
func (p Principal) Can(permission string) bool {
	if p.Role == "" {
		return false
	}
	if !RoleHasPermission(p.Role, permission) {
		return false
	}
	if len(p.Scopes) == 0 {
		return true
	}
	return p.Scopes["*"] || p.Scopes[permission]
}

type principalContextKey struct{}

func withPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, p)
}

func principalFromContext(ctx context.Context) Principal {
	p, _ := ctx.Value(principalContextKey{}).(Principal)
	return p
}

func parseScopes(raw string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out[part] = true
		}
	}
	return out
}

func (s *Server) principalFromRequest(r *http.Request) (Principal, bool) {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		token := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
		if s.tokenEqual(token) {
			return Principal{Kind: "bootstrap", ID: "bootstrap", Name: "admin", Role: RoleOwner}, true
		}
		if s.deps.Store != nil && strings.HasPrefix(token, "bh_") {
			t, err := s.deps.Store.AdminAPITokenByHash(r.Context(), store.AdminTokenHash(token))
			if err == nil && t != nil && !t.Revoked && !tokenExpired(t.ExpiresAt, s.clock()) {
				_ = s.deps.Store.TouchAdminAPIToken(r.Context(), t.ID, s.clock().Format(time.RFC3339))
				return Principal{Kind: "api_token", ID: t.ID, Name: t.Name, Role: t.Role, Scopes: parseScopes(t.Scopes), TokenID: t.ID}, true
			}
		}
		return Principal{}, false
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" || s.deps.Store == nil {
		return Principal{}, false
	}
	sessionID, ok := s.parseAccess(c.Value)
	if !ok {
		return Principal{}, false
	}
	session, err := s.deps.Store.AdminSessionByID(r.Context(), sessionID)
	if err != nil || session == nil || session.Revoked {
		return Principal{}, false
	}
	if session.AdminTokenHash == "" || !hmacEqual(session.AdminTokenHash, s.adminTokenHash()) {
		return Principal{}, false
	}
	if exp, err := time.Parse(time.RFC3339, session.ExpiresAt); err != nil || !s.clock().Before(exp) {
		return Principal{}, false
	}
	return s.principalFromSession(r.Context(), session)
}

func (s *Server) principalFromSession(ctx context.Context, session *store.AdminSession) (Principal, bool) {
	switch session.PrincipalKind {
	case "user":
		if s.deps.Store == nil {
			return Principal{}, false
		}
		u, err := s.deps.Store.AdminUserByID(ctx, session.PrincipalID)
		if err != nil || u == nil || u.Disabled {
			return Principal{}, false
		}
		name := u.Username
		if strings.TrimSpace(u.DisplayName) != "" {
			name = u.DisplayName
		}
		return Principal{Kind: "user", ID: u.ID, Name: name, Role: u.Role}, true
	case "api_token":
		if s.deps.Store == nil {
			return Principal{}, false
		}
		t, err := s.deps.Store.AdminAPITokenByID(ctx, session.PrincipalID)
		if err != nil || t == nil || t.Revoked || tokenExpired(t.ExpiresAt, s.clock()) {
			return Principal{}, false
		}
		return Principal{Kind: "api_token", ID: t.ID, Name: t.Name, Role: t.Role, Scopes: parseScopes(t.Scopes), TokenID: t.ID}, true
	default:
		return Principal{Kind: "bootstrap", ID: "bootstrap", Name: "admin", Role: RoleOwner}, true
	}
}

func tokenExpired(expiresAt string, now time.Time) bool {
	if strings.TrimSpace(expiresAt) == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return true
	}
	return !now.Before(t)
}

func hmacEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// --- password hashing (PBKDF2-HMAC-SHA256, stdlib) ---

const pbkdf2Iterations = 210000

func hashAdminPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := randRead(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2Key([]byte(password), salt, pbkdf2Iterations, 32)
	if err != nil {
		return "", err
	}
	return "pbkdf2-sha256$" + formatInt(pbkdf2Iterations) + "$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key), nil
}

func verifyAdminPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := parseIntStrict(parts[1])
	if err != nil || iter < 1000 || iter > 2_000_000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) < 8 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2Key([]byte(password), salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

// --- audit middleware / helpers ---

type auditStatusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *auditStatusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *auditStatusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *auditStatusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// require authenticates the request, enforces permission, exposes the principal
// in the request context, and records one audit row for mutating methods.
func (s *Server) require(permission string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.principalFromRequest(r)
		if !ok {
			if session, refreshed, err := s.refreshSession(w, r); err == nil && refreshed {
				p, ok = s.principalFromSession(r.Context(), session)
			}
		}
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "登录状态已失效，请重新登录")
			return
		}
		if permission != "" && !p.Can(permission) {
			s.recordAdminAudit(r, p, http.StatusForbidden, "permission denied: "+permission)
			writeError(w, http.StatusForbidden, "forbidden", "当前账号没有执行此操作的权限")
			return
		}
		rec := &auditStatusRecorder{ResponseWriter: w}
		r = r.WithContext(withPrincipal(r.Context(), p))
		var detail string
		if isAuditMutation(r) {
			detail = captureAuditDetail(r)
		}
		h(rec, r)
		if isAuditMutation(r) {
			s.recordAdminAudit(r, p, rec.status, detail)
		}
	}
}

func isAuditMutation(r *http.Request) bool {
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

func captureAuditDetail(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 16<<10))
	if err != nil {
		return ""
	}
	r.Body = io.NopCloser(strings.NewReader(string(raw)))
	if len(strings.TrimSpace(string(raw))) == 0 {
		return ""
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return ""
	}
	redactSecrets(v)
	out, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	if len(out) > 4000 {
		out = out[:4000]
	}
	return string(out)
}

func redactSecrets(v any) {
	switch m := v.(type) {
	case map[string]any:
		for k, val := range m {
			lower := strings.ToLower(k)
			if strings.Contains(lower, "password") || strings.Contains(lower, "token") ||
				strings.Contains(lower, "secret") || strings.Contains(lower, "api_key") ||
				strings.Contains(lower, "apikey") || lower == "authorization" {
				m[k] = "***"
				continue
			}
			redactSecrets(val)
		}
	case []any:
		for _, item := range m {
			redactSecrets(item)
		}
	}
}

func (s *Server) recordAdminAudit(r *http.Request, p Principal, status int, detail string) {
	if s.deps.Store == nil {
		return
	}
	id, err := randomURLToken(12)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
	defer cancel()
	entry := store.AdminAuditEntry{
		ID: id, ActorKind: p.Kind, ActorID: p.ID, ActorName: p.Name, ActorRole: p.Role,
		Method: r.Method, Path: r.URL.Path, Action: r.Method + " " + r.URL.Path,
		Status: status, IP: loginClientIP(r), UserAgent: truncateForAudit(r.UserAgent(), 256),
		Detail: truncateForAudit(detail, 4000), CreatedAt: s.clock().Format(time.RFC3339),
	}
	if p.Kind == "" {
		entry.ActorKind, entry.ActorID, entry.ActorName, entry.ActorRole = "anonymous", "", "", ""
	}
	if err := s.deps.Store.AddAdminAudit(ctx, entry); err != nil {
		s.deps.Logger.Warn("admin audit write failed", "component", "admin", "error", err.Error())
	}
}

func truncateForAudit(s string, max int) string {
	if len([]rune(s)) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// small wrappers keep crypto/pbkdf2 and random read isolated for tests.
func randRead(b []byte) (int, error) {
	return rand.Read(b)
}

func pbkdf2Key(password, salt []byte, iter, keyLen int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, string(password), salt, iter, keyLen)
}

func formatInt(n int) string               { return strconv.Itoa(n) }
func parseIntStrict(s string) (int, error) { return strconv.Atoi(s) }
