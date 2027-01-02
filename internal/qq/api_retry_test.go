package qq

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAPIInvalidTokenRefreshesAndRetries(t *testing.T) {
	cases := []struct {
		name string
		fail func(http.ResponseWriter)
	}{
		{"http 401", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":40011027,"message":"token invalid"}`))
		}},
		{"business code on 200", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"code":40011027,"message":"token invalid"}`))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tokenCalls, msgCalls atomic.Int64
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/app/getAppAccessToken":
					n := tokenCalls.Add(1)
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"access_token":"tok-` + string(rune('0'+int(n))) + `","expires_in":"7200"}`))
				case "/v2/groups/G1/messages":
					msgCalls.Add(1)
					if r.Header.Get("Authorization") != "QQBot tok-1" && r.Header.Get("Authorization") != "QQBot tok-2" {
						t.Errorf("unexpected authorization %q", r.Header.Get("Authorization"))
					}
					if msgCalls.Load() == 1 {
						tc.fail(w)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"id":"MSG-OK","ext_info":{"ref_idx":"REF-1"}}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			client := NewClient(srv.URL, NewTokenManager("app", "secret", srv.URL, srv.Client()), srv.Client())
			resp, err := client.SendGroupMessage(context.Background(), "G1", SendMessageRequest{MsgType: MsgTypeText, Content: "hi"})
			if err != nil {
				t.Fatalf("SendGroupMessage: %v", err)
			}
			if resp.ID != "MSG-OK" {
				t.Fatalf("response id = %q", resp.ID)
			}
			if tokenCalls.Load() != 2 || msgCalls.Load() != 2 {
				t.Fatalf("token calls=%d message calls=%d, want 2/2", tokenCalls.Load(), msgCalls.Load())
			}
		})
	}
}

func TestTokenInvalidateClearsOnlyTheRejectedToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/app/getAppAccessToken") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok-1","expires_in":"7200"}`))
	}))
	defer srv.Close()
	tm := NewTokenManager("app", "secret", srv.URL, srv.Client())
	tok, err := tm.Token(context.Background(), false)
	if err != nil || tok != "tok-1" {
		t.Fatalf("token = %q, %v", tok, err)
	}
	tm.Invalidate("stale-token")
	if got := tm.Cached(); got != "tok-1" {
		t.Fatalf("unrelated invalidation cleared the token: %q", got)
	}
	tm.Invalidate("tok-1")
	if got := tm.Cached(); got != "" {
		t.Fatalf("matching invalidation did not clear the token: %q", got)
	}
}
