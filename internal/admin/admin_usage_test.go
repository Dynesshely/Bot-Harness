package admin

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/dynesshely/bot-harness/internal/store"
)

func TestUsageEndpoint(t *testing.T) {
	h := newAdminTestHarness(t)
	if err := h.store.RecordModelUsage(context.Background(), store.ModelUsageInput{
		Purpose: "main", Provider: "legacy", Model: "test-model",
		PromptTokens: 5, CompletionTokens: 2, TotalTokens: 7, LatencyMS: 12, Success: true,
		CreatedAt: time.Now().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("record: %v", err)
	}
	resp := h.get(t, "/api/usage?hours=24")
	if resp.status != http.StatusOK {
		t.Fatalf("usage status = %d %s", resp.status, resp.body)
	}
	data := resp.data(t)
	items, _ := data["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %+v", data["items"])
	}
	summary, _ := data["summary"].([]any)
	if len(summary) != 1 {
		t.Fatalf("summary = %+v", data["summary"])
	}
}
