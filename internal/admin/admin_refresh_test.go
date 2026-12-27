package admin

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func adminTestCookieNamed(t *testing.T, resp *adminTestResponse, name string) string {
	t.Helper()
	for _, raw := range resp.header.Values("Set-Cookie") {
		if !strings.HasPrefix(raw, name+"=") {
			continue
		}
		pair := strings.SplitN(raw, ";", 2)[0]
		_, value, _ := strings.Cut(pair, "=")
		return value
	}
	t.Fatalf("response did not set the %s cookie (headers %v)", name, resp.header)
	return ""
}

func adminTestWithCookies(cookies ...*http.Cookie) func(*http.Request) {
	return func(req *http.Request) {
		req.Header.Del("Authorization")
		for _, c := range cookies {
			req.AddCookie(c)
		}
	}
}

func TestRefreshTokenRotatesAndOutlivesAccessExpiry(t *testing.T) {
	h := newAdminTestHarness(t)
	clock := time.Now()
	h.server.now = func() time.Time { return clock }

	login := h.post(t, "/api/auth/login", map[string]any{"token": adminTestToken})
	h.wantOK(t, login)
	access := adminTestCookieNamed(t, login, sessionCookie)
	refresh := adminTestCookieNamed(t, login, refreshCookie)
	if access == "" || refresh == "" {
		t.Fatalf("login must set both cookies, access=%q refresh=%q", access, refresh)
	}

	// The access cookie works while fresh.
	h.wantOK(t, h.request(t, http.MethodGet, "/api/status", nil, adminTestWithCookies(
		&http.Cookie{Name: sessionCookie, Value: access},
		&http.Cookie{Name: refreshCookie, Value: refresh},
	)))

	// Advance past the access TTL; the refresh token is still valid.
	clock = clock.Add(defaultAccessTTL + time.Minute)
	h.wantError(t, h.request(t, http.MethodGet, "/api/status", nil, adminTestWithCookie(access)),
		http.StatusUnauthorized, "unauthorized")

	// /api/auth/me silently refreshes and hands out a fresh access cookie.
	me := h.request(t, http.MethodGet, "/api/auth/me", nil, adminTestWithCookies(
		&http.Cookie{Name: refreshCookie, Value: refresh},
	))
	meData := h.wantOK(t, me)
	if meData["authenticated"] != true {
		t.Fatalf("me after refresh = %#v", meData)
	}
	newAccess := adminTestCookieNamed(t, me, sessionCookie)
	newRefresh := adminTestCookieNamed(t, me, refreshCookie)
	if newAccess == "" || newAccess == access || newRefresh == "" || newRefresh == refresh {
		t.Fatalf("refresh must rotate cookies: access=%q->%q refresh=%q->%q", access, newAccess, refresh, newRefresh)
	}
	h.wantOK(t, h.request(t, http.MethodGet, "/api/status", nil, adminTestWithCookie(newAccess)))

	// The rotated-away refresh token cannot be replayed.
	h.wantError(t, h.request(t, http.MethodPost, "/api/auth/refresh", nil, adminTestWithCookies(
		&http.Cookie{Name: refreshCookie, Value: refresh},
	)), http.StatusUnauthorized, "unauthorized")
}

func TestLogoutRevokesRefreshSession(t *testing.T) {
	h := newAdminTestHarness(t)
	login := h.post(t, "/api/auth/login", map[string]any{"token": adminTestToken})
	h.wantOK(t, login)
	access := adminTestCookieNamed(t, login, sessionCookie)
	refresh := adminTestCookieNamed(t, login, refreshCookie)

	logout := h.request(t, http.MethodPost, "/api/auth/logout", nil, adminTestWithCookies(
		&http.Cookie{Name: sessionCookie, Value: access},
		&http.Cookie{Name: refreshCookie, Value: refresh},
	))
	h.wantOK(t, logout)
	h.wantError(t, h.request(t, http.MethodPost, "/api/auth/refresh", nil, adminTestWithCookies(
		&http.Cookie{Name: refreshCookie, Value: refresh},
	)), http.StatusUnauthorized, "unauthorized")
	h.wantError(t, h.request(t, http.MethodGet, "/api/status", nil, adminTestWithCookie(access)),
		http.StatusUnauthorized, "unauthorized")
}

func TestAdminTokenRotationInvalidatesRefreshToken(t *testing.T) {
	h := newAdminTestHarness(t)
	login := h.post(t, "/api/auth/login", map[string]any{"token": adminTestToken})
	h.wantOK(t, login)
	refresh := adminTestCookieNamed(t, login, refreshCookie)

	h.wantOK(t, h.put(t, "/api/config", map[string]any{"admin_token": "rotated-token"}))
	h.wantError(t, h.request(t, http.MethodPost, "/api/auth/refresh", nil, adminTestWithCookies(
		&http.Cookie{Name: refreshCookie, Value: refresh},
	)), http.StatusUnauthorized, "unauthorized")
	relogin := h.post(t, "/api/auth/login", map[string]any{"token": "rotated-token"})
	h.wantOK(t, relogin)
}
