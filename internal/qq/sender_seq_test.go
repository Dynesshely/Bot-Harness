package qq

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

func TestMarkdownFallbackKeepsStartSeqAndQuote(t *testing.T) {
	var mu sync.Mutex
	var requests []SendMessageRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/app/getAppAccessToken":
			_, _ = io.WriteString(w, `{"access_token":"tok","expires_in":"7200"}`)
		case strings.Contains(r.URL.Path, "/messages"):
			var body SendMessageRequest
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			requests = append(requests, body)
			n := len(requests)
			mu.Unlock()
			if n == 1 {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"code":304036,"message":"no markdown permission"}`)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"MSG-1","ext_info":{"ref_idx":"REF-OUT"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client := NewClient(srv.URL, NewTokenManager("app", "secret", srv.URL, srv.Client()), srv.Client())
	sender := NewSender(client, nil)
	_, err := sender.Send(context.Background(), SendOptions{
		GroupOpenID: "G1", MsgID: "MSG-IN", StartSeq: 1, QuoteMessageID: "REF-IN",
		Markdown: true, MaxChars: 200, MaxSegments: 1,
	}, "hello")
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	for i, req := range requests {
		if req.MsgSeq != 2 {
			t.Fatalf("request %d msg_seq = %d, want 2", i, req.MsgSeq)
		}
		if req.MessageRef == nil || req.MessageRef.MessageID != "REF-IN" {
			t.Fatalf("request %d quote = %+v, want REF-IN", i, req.MessageRef)
		}
	}
	if requests[0].MsgType != MsgTypeMarkdown || requests[1].MsgType != MsgTypeText {
		t.Fatalf("msg types = %d/%d, want markdown then text", requests[0].MsgType, requests[1].MsgType)
	}
}
