package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestChatRoutesByPurposeAndFallsBack(t *testing.T) {
	var mu sync.Mutex
	type call struct{ path, model, auth string }
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		calls = append(calls, call{path: r.URL.Path, model: body.Model, auth: r.Header.Get("Authorization")})
		mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/bad/") {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":{"message":"unavailable"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"routed-good","choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{"total_tokens":3}}`)
	}))
	defer srv.Close()
	client := NewClient("http://legacy.invalid", "legacy-key", srv.Client())
	client.SetRetryPolicy(1, 0)
	client.SetRouteResolver(func(purpose string) []Route {
		if purpose != "main" {
			return nil
		}
		return []Route{
			{Provider: "primary", BaseURL: srv.URL + "/bad", APIKey: "key-1", Model: "routed-bad"},
			{Provider: "backup", BaseURL: srv.URL + "/good", APIKey: "key-2", Model: "routed-good"},
		}
	})
	res, err := client.Chat(context.Background(), ChatRequest{
		Purpose: "main", Model: "legacy-model", Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if res.Text != "ok" || res.Model != "routed-good" {
		t.Fatalf("result = %+v", res)
	}
	if len(calls) != 2 {
		t.Fatalf("calls = %+v", calls)
	}
	if calls[0].path != "/bad/chat/completions" || calls[0].model != "routed-bad" || calls[0].auth != "Bearer key-1" {
		t.Fatalf("first route call = %+v", calls[0])
	}
	if calls[1].path != "/good/chat/completions" || calls[1].model != "routed-good" || calls[1].auth != "Bearer key-2" {
		t.Fatalf("fallback route call = %+v", calls[1])
	}
}

func TestChatUnknownPurposeUsesLegacyEndpoint(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/legacy/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer legacy-key" {
			t.Errorf("auth = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"legacy","choices":[{"message":{"content":"hi"}}]}`)
	}))
	defer srv.Close()
	client := NewClient(srv.URL+"/legacy", "legacy-key", srv.Client())
	client.SetRouteResolver(func(string) []Route { return nil })
	res, err := client.Chat(context.Background(), ChatRequest{Purpose: "not-configured", Model: "legacy", Messages: []Message{{Role: RoleUser, Content: "x"}}})
	if err != nil || res.Text != "hi" || calls != 1 {
		t.Fatalf("res=%+v err=%v calls=%d", res, err, calls)
	}
}
