package admin

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dynesshely/bot-harness/internal/store"
)

func validUsername(name string) bool {
	if len(name) < 3 || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '.' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func (s *Server) handleListAdmins(w http.ResponseWriter, r *http.Request) {
	users, err := s.deps.Store.ListAdminUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if users == nil {
		users = []store.AdminUser{}
	}
	writeOK(w, map[string]any{"items": users, "count": len(users)})
}

func (s *Server) handleCreateAdmin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
		Role        string `json:"role"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	username := strings.TrimSpace(body.Username)
	role := strings.TrimSpace(body.Role)
	if !validUsername(username) {
		writeError(w, http.StatusBadRequest, "invalid_request", "用户名需为 3-64 位字母/数字/_.-")
		return
	}
	if !ValidRole(role) {
		writeError(w, http.StatusBadRequest, "invalid_request", "role 只能是 owner/admin/operator/viewer")
		return
	}
	if len(body.Password) < 8 {
		writeError(w, http.StatusBadRequest, "invalid_request", "密码至少 8 位")
		return
	}
	hash, err := hashAdminPassword(body.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "无法生成密码哈希")
		return
	}
	id, err := randomURLToken(12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "无法创建账号")
		return
	}
	now := s.clock().Format(time.RFC3339)
	user := store.AdminUser{
		ID: id, Username: username, DisplayName: strings.TrimSpace(body.DisplayName),
		PasswordHash: hash, Role: role, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.deps.Store.CreateAdminUser(r.Context(), user); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "conflict", "用户名已存在")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeOK(w, map[string]any{"item": user})
}

func (s *Server) handleUpdateAdmin(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	user, err := s.deps.Store.AdminUserByID(r.Context(), id)
	if err != nil || user == nil {
		writeError(w, http.StatusNotFound, "not_found", "管理员不存在")
		return
	}
	var body struct {
		DisplayName *string `json:"display_name"`
		Role        *string `json:"role"`
		Disabled    *bool   `json:"disabled"`
		Password    *string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	role := user.Role
	if body.Role != nil {
		role = strings.TrimSpace(*body.Role)
		if !ValidRole(role) {
			writeError(w, http.StatusBadRequest, "invalid_request", "role 只能是 owner/admin/operator/viewer")
			return
		}
	}
	disabled := user.Disabled
	if body.Disabled != nil {
		disabled = *body.Disabled
	}
	displayName := user.DisplayName
	if body.DisplayName != nil {
		displayName = strings.TrimSpace(*body.DisplayName)
	}
	hash := user.PasswordHash
	if body.Password != nil && *body.Password != "" {
		if len(*body.Password) < 8 {
			writeError(w, http.StatusBadRequest, "invalid_request", "密码至少 8 位")
			return
		}
		hash, err = hashAdminPassword(*body.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "无法生成密码哈希")
			return
		}
	}
	// Never remove the last enabled owner.
	if user.Role == RoleOwner && !user.Disabled && (role != RoleOwner || disabled) {
		owners, err := s.deps.Store.CountEnabledOwners(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		if owners <= 1 {
			writeError(w, http.StatusConflict, "conflict", "至少保留一个启用的 owner")
			return
		}
	}
	if disabled && !user.Disabled {
		p := principalFromContext(r.Context())
		if p.ID == user.ID {
			writeError(w, http.StatusBadRequest, "invalid_request", "不能禁用当前登录账号")
			return
		}
	}
	now := s.clock().Format(time.RFC3339)
	if err := s.deps.Store.UpdateAdminUser(r.Context(), user.ID, displayName, role, hash, disabled, now); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	user.DisplayName, user.Role, user.Disabled, user.UpdatedAt = displayName, role, disabled, now
	writeOK(w, map[string]any{"item": user})
}

func (s *Server) handleDeleteAdmin(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	user, err := s.deps.Store.AdminUserByID(r.Context(), id)
	if err != nil || user == nil {
		writeError(w, http.StatusNotFound, "not_found", "管理员不存在")
		return
	}
	if p := principalFromContext(r.Context()); p.ID == user.ID {
		writeError(w, http.StatusBadRequest, "invalid_request", "不能删除当前登录账号")
		return
	}
	if user.Role == RoleOwner && !user.Disabled {
		owners, err := s.deps.Store.CountEnabledOwners(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		if owners <= 1 {
			writeError(w, http.StatusConflict, "conflict", "至少保留一个启用的 owner")
			return
		}
	}
	ok, err := s.deps.Store.DeleteAdminUser(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "管理员不存在")
		return
	}
	writeOK(w, map[string]any{"deleted": true})
}

func (s *Server) handleListTokens(w http.ResponseWriter, r *http.Request) {
	items, err := s.deps.Store.ListAdminAPITokens(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if items == nil {
		items = []store.AdminAPIToken{}
	}
	writeOK(w, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string   `json:"name"`
		Role      string   `json:"role"`
		Scopes    []string `json:"scopes"`
		ExpiresAt string   `json:"expires_at"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	name := strings.TrimSpace(body.Name)
	role := strings.TrimSpace(body.Role)
	if name == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "name 不能为空")
		return
	}
	if !ValidRole(role) {
		writeError(w, http.StatusBadRequest, "invalid_request", "role 只能是 owner/admin/operator/viewer")
		return
	}
	known := map[string]bool{"*": true}
	for _, p := range allPermissions {
		known[p] = true
	}
	var scopes []string
	for _, sc := range body.Scopes {
		sc = strings.TrimSpace(sc)
		if sc == "" {
			continue
		}
		if !known[sc] {
			writeError(w, http.StatusBadRequest, "invalid_request", "未知 scope: "+sc)
			return
		}
		scopes = append(scopes, sc)
	}
	expires := strings.TrimSpace(body.ExpiresAt)
	if expires != "" {
		t, err := time.Parse(time.RFC3339, expires)
		if err != nil || !t.After(s.clock()) {
			writeError(w, http.StatusBadRequest, "invalid_request", "expires_at 必须是未来的 RFC3339 时间")
			return
		}
		expires = t.Format(time.RFC3339)
	}
	plain, err := randomURLToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "无法生成 token")
		return
	}
	plain = "bh_" + plain
	id, _ := randomURLToken(12)
	p := principalFromContext(r.Context())
	now := s.clock().Format(time.RFC3339)
	t := store.AdminAPIToken{
		ID: id, Name: name, TokenHash: store.AdminTokenHash(plain), Role: role,
		Scopes: strings.Join(scopes, ","), CreatedBy: p.ID, CreatedAt: now, ExpiresAt: expires,
	}
	if err := s.deps.Store.CreateAdminAPIToken(r.Context(), t); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeOK(w, map[string]any{"item": t, "token": plain})
}

func (s *Server) handleRevokeToken(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "id 不能为空")
		return
	}
	ok, err := s.deps.Store.RevokeAdminAPIToken(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "token 不存在或已吊销")
		return
	}
	writeOK(w, map[string]any{"revoked": true})
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := 0
	if raw := strings.TrimSpace(q.Get("status")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 || v > 999 {
			writeError(w, http.StatusBadRequest, "invalid_request", "status 必须是整数")
			return
		}
		status = v
	}
	items, total, err := s.deps.Store.ListAdminAudit(r.Context(), store.AdminAuditFilter{
		ActorID: strings.TrimSpace(q.Get("actor_id")),
		Action:  strings.TrimSpace(q.Get("action")),
		Method:  strings.TrimSpace(q.Get("method")),
		Status:  status,
		From:    strings.TrimSpace(q.Get("from")),
		To:      strings.TrimSpace(q.Get("to")),
		Limit:   queryInt(r, "limit", 100),
		Offset:  queryInt(r, "offset", 0),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if items == nil {
		items = []store.AdminAuditEntry{}
	}
	writeOK(w, map[string]any{"items": items, "count": len(items), "total": total})
}
