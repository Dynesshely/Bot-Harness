package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func cookieHeaderFrom(resp *adminTestResponse) string {
	var parts []string
	for _, raw := range resp.header.Values("Set-Cookie") {
		if i := strings.Index(raw, ";"); i >= 0 {
			raw = raw[:i]
		}
		if strings.HasPrefix(raw, sessionCookie+"=") || strings.HasPrefix(raw, refreshCookie+"=") {
			parts = append(parts, raw)
		}
	}
	return strings.Join(parts, "; ")
}

func (h *adminTestHarness) requestWithoutBearer(t *testing.T, method, path string, body any, cookie string) *adminTestResponse {
	t.Helper()
	return h.request(t, method, path, body, func(req *http.Request) {
		req.Header.Del("Authorization")
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
	})
}

func TestAdminPasswordRBACAndAudit(t *testing.T) {
	h := newAdminTestHarness(t)

	// Create a viewer account through the bootstrap owner.
	create := h.post(t, "/api/admins", map[string]any{
		"username": "viewer1", "password": "viewer-pass-123", "display_name": "只读", "role": "viewer",
	})
	if create.status != http.StatusOK {
		t.Fatalf("create admin failed: %d %s", create.status, create.body)
	}
	id, _ := create.data(t)["item"].(map[string]any)["id"].(string)
	if id == "" {
		t.Fatal("created admin has no id")
	}

	// Wrong password is rejected and audited.
	bad := h.requestWithoutBearer(t, http.MethodPost, "/api/auth/login", map[string]any{"username": "viewer1", "password": "wrong"}, "")
	if bad.status != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d", bad.status)
	}

	// Correct password issues a session with viewer role.
	login := h.requestWithoutBearer(t, http.MethodPost, "/api/auth/login", map[string]any{"username": "viewer1", "password": "viewer-pass-123"}, "")
	if login.status != http.StatusOK {
		t.Fatalf("password login failed: %d %s", login.status, login.body)
	}
	cookie := cookieHeaderFrom(login)
	if cookie == "" {
		t.Fatal("password login did not set cookies")
	}

	// Viewer can read config but cannot write it.
	if got := h.requestWithoutBearer(t, http.MethodGet, "/api/config", nil, cookie); got.status != http.StatusOK {
		t.Fatalf("viewer config read status = %d %s", got.status, got.body)
	}
	denied := h.requestWithoutBearer(t, http.MethodPut, "/api/config", map[string]any{"temperature": 0.5}, cookie)
	if denied.status != http.StatusForbidden {
		t.Fatalf("viewer config write status = %d %s", denied.status, denied.body)
	}

	// Viewer cannot manage admins or read audit.
	if got := h.requestWithoutBearer(t, http.MethodGet, "/api/admins", nil, cookie); got.status != http.StatusForbidden {
		t.Fatalf("viewer admins status = %d", got.status)
	}
	if got := h.requestWithoutBearer(t, http.MethodGet, "/api/audit", nil, cookie); got.status != http.StatusForbidden {
		t.Fatalf("viewer audit status = %d", got.status)
	}

	// Reading /api/auth/me reports role and permissions.
	me := h.requestWithoutBearer(t, http.MethodGet, "/api/auth/me", nil, cookie)
	if me.status != http.StatusOK {
		t.Fatalf("me status = %d", me.status)
	}
	meData := me.data(t)
	if meData["authenticated"] != true || meData["role"] != RoleViewer || meData["username"] != "只读" {
		t.Fatalf("me data = %+v", meData)
	}
	perms, _ := meData["permissions"].([]any)
	if len(perms) == 0 {
		t.Fatalf("me permissions empty: %+v", meData)
	}

	// Owner audits include the denied attempt and login events; secret values
	// in mutating bodies must be redacted.
	audit := h.get(t, "/api/audit?limit=100")
	if audit.status != http.StatusOK {
		t.Fatalf("audit status = %d %s", audit.status, audit.body)
	}
	items, _ := audit.data(t)["items"].([]any)
	if len(items) < 3 {
		t.Fatalf("expected audit rows for login/config/token changes, got %d: %s", len(items), audit.body)
	}
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		if strings.Contains(item["detail"].(string), "viewer-pass-123") {
			t.Fatalf("password leaked into audit detail: %+v", item)
		}
	}

	// Secret redaction in a config mutation body.
	if put := h.put(t, "/api/config", map[string]any{"openai_api_key": "sk-super-secret"}); put.status != http.StatusOK {
		t.Fatalf("owner config write failed: %d %s", put.status, put.body)
	}
	audit = h.get(t, "/api/audit?action=/api/config&limit=20")
	rawAudit := string(audit.body)
	if strings.Contains(rawAudit, "sk-super-secret") {
		t.Fatalf("API key leaked into audit: %s", rawAudit)
	}
	if !strings.Contains(rawAudit, "***") {
		t.Fatalf("audit detail did not redact body: %s", rawAudit)
	}
}

func TestAdminAPITokenScopesAndUsers(t *testing.T) {
	h := newAdminTestHarness(t)

	// Token with role admin but restricted to config.read.
	created := h.post(t, "/api/tokens", map[string]any{
		"name": "readonly-config", "role": "admin", "scopes": []string{PermConfigRead},
	})
	if created.status != http.StatusOK {
		t.Fatalf("create token failed: %d %s", created.status, created.body)
	}
	data := created.data(t)
	plain, _ := data["token"].(string)
	if !strings.HasPrefix(plain, "bh_") {
		t.Fatalf("token = %q", plain)
	}
	item, _ := data["item"].(map[string]any)
	if _, exists := item["token_hash"]; exists {
		t.Fatal("token hash must not be serialized")
	}
	tokenID, _ := item["id"].(string)

	// Bearer API token works for config.read...
	req := h.request(t, http.MethodGet, "/api/config", nil, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+plain) })
	if req.status != http.StatusOK {
		t.Fatalf("scoped token read status = %d %s", req.status, req.body)
	}
	// ...but not for clients write outside its scope, nor admins.manage.
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/api/config", map[string]any{"temperature": 0.4}},
		{http.MethodPost, "/api/admins", map[string]any{"username": "x1", "password": "12345678", "role": "viewer"}},
	} {
		resp := h.request(t, tc.method, tc.path, tc.body, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+plain) })
		if resp.status != http.StatusForbidden {
			t.Fatalf("%s %s with restricted token = %d %s", tc.method, tc.path, resp.status, resp.body)
		}
	}

	// Revoking the token makes it immediately unusable.
	rev := h.request(t, http.MethodDelete, "/api/tokens/"+tokenID, nil)
	if rev.status != http.StatusOK {
		t.Fatalf("revoke token failed: %d %s", rev.status, rev.body)
	}
	after := h.request(t, http.MethodGet, "/api/config", nil, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+plain) })
	if after.status != http.StatusUnauthorized {
		t.Fatalf("revoked token status = %d %s", after.status, after.body)
	}

	// Token list does not expose the hash and reports the revoked state.
	list := h.get(t, "/api/tokens")
	if list.status != http.StatusOK || strings.Contains(string(list.body), "token_hash") {
		t.Fatalf("token list = %d %s", list.status, list.body)
	}
}

func TestAdminCannotRemoveLastOwnerOrSelf(t *testing.T) {
	h := newAdminTestHarness(t)
	created := h.post(t, "/api/admins", map[string]any{
		"username": "owner2", "password": "owner-pass-123", "role": RoleOwner,
	})
	if created.status != http.StatusOK {
		t.Fatalf("create owner failed: %d %s", created.status, created.body)
	}
	id, _ := created.data(t)["item"].(map[string]any)["id"].(string)
	// Bootstrap owner is not a user row; removing owner2 would leave zero
	// enabled owner accounts.
	del := h.request(t, http.MethodDelete, "/api/admins/"+id, nil)
	if del.status != http.StatusConflict {
		t.Fatalf("delete last owner status = %d %s", del.status, del.body)
	}
	// Login as owner2 and try deleting itself: also refused.
	login := h.requestWithoutBearer(t, http.MethodPost, "/api/auth/login", map[string]any{"username": "owner2", "password": "owner-pass-123"}, "")
	cookie := cookieHeaderFrom(login)
	self := h.requestWithoutBearer(t, http.MethodDelete, "/api/admins/"+id, nil, cookie)
	if self.status != http.StatusBadRequest && self.status != http.StatusForbidden {
		// With a session, owner can call admins.manage; self-delete is a 400.
		t.Fatalf("self delete status = %d %s", self.status, self.body)
	}
	var parsed map[string]any
	_ = json.Unmarshal(self.body, &parsed)
	if parsed["ok"] == true {
		t.Fatalf("self delete unexpectedly succeeded: %s", self.body)
	}
}
