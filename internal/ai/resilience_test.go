package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestChatRetries429And5xxThenSucceeds(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int64
			var sawZeroTemperature atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				if temp, ok := body["temperature"]; ok {
					if v, _ := temp.(float64); v == 0 {
						sawZeroTemperature.Store(true)
					}
				}
				if n < 3 {
					w.WriteHeader(status)
					_, _ = io.WriteString(w, "{\"error\":{\"message\":\"busy\"}}")
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, "{\"choices\":[{\"message\":{\"content\":\"ok\"}}]}")
			}))
			defer srv.Close()
			client := NewClient(srv.URL, "k", srv.Client())
			client.SetRetryPolicy(3, time.Millisecond)
			res, err := client.Chat(context.Background(), ChatRequest{
				Model: "m", Temperature: 0, Messages: []Message{{Role: RoleUser, Content: "x"}},
			})
			if err != nil {
				t.Fatalf("Chat: %v", err)
			}
			if res.Text != "ok" || calls.Load() != 3 {
				t.Fatalf("res=%+v calls=%d", res, calls.Load())
			}
			if !sawZeroTemperature.Load() {
				t.Fatal("temperature=0 must be sent explicitly")
			}
		})
	}
}

func TestChatDoesNotRetry4xx(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, "{\"error\":{\"message\":\"bad request\"}}")
	}))
	defer srv.Close()
	client := NewClient(srv.URL, "k", srv.Client())
	client.SetRetryPolicy(3, time.Millisecond)
	if _, err := client.Chat(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: RoleUser, Content: "x"}}}); err == nil {
		t.Fatal("expected 400 error")
	}
	if calls.Load() != 1 {
		t.Fatalf("400 must not retry: calls=%d", calls.Load())
	}
}

func TestChatStopsRetryWhenContextCancelled(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "{\"error\":{\"message\":\"down\"}}")
	}))
	defer srv.Close()
	client := NewClient(srv.URL, "k", srv.Client())
	client.SetRetryPolicy(5, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := client.Chat(ctx, ChatRequest{Model: "m", Messages: []Message{{Role: RoleUser, Content: "x"}}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("cancelled context must stop retrying: calls=%d", calls.Load())
	}
}
