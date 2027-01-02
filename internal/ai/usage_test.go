package ai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestChatObserverReportsSuccessAndFailure(t *testing.T) {
	var mu sync.Mutex
	var events []UsageEvent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "fail") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, "{\"error\":{\"message\":\"bad\"}}")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{\"model\":\"m-1\",\"choices\":[{\"message\":{\"content\":\"ok\"}}],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":4,\"total_tokens\":7}}")
	}))
	defer srv.Close()
	client := NewClient(srv.URL+"/good", "k", srv.Client())
	client.SetUsageObserver(func(ev UsageEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	})
	if _, err := client.Chat(context.Background(), ChatRequest{Purpose: "main", Model: "m", Messages: []Message{{Role: RoleUser, Content: "x"}}}); err != nil {
		t.Fatalf("chat: %v", err)
	}
	bad := NewClient(srv.URL+"/fail", "k", srv.Client())
	bad.SetUsageObserver(func(ev UsageEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	})
	if _, err := bad.Chat(context.Background(), ChatRequest{Purpose: "polish", Model: "m2", Messages: []Message{{Role: RoleUser, Content: "x"}}}); err == nil {
		t.Fatal("expected bad request error")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(events) != 2 {
		t.Fatalf("events = %+v", events)
	}
	if !events[0].Success || events[0].Purpose != "main" || events[0].TotalTokens != 7 || events[0].Model != "m-1" || events[0].Provider != "legacy" {
		t.Fatalf("success event = %+v", events[0])
	}
	if events[1].Success || events[1].Purpose != "polish" || events[1].Model != "m2" || events[1].Error == "" {
		t.Fatalf("failure event = %+v", events[1])
	}
}
