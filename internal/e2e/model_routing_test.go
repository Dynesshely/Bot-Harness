package e2e

import (
	"context"
	"fmt"
	"testing"
)

// A configured main route must override the legacy model/endpoint for the
// actual model request (and preserve the configured provider key).
func TestMainPurposeUsesConfiguredProviderRoute(t *testing.T) {
	h := newHarness(t)
	h.apply(t, fmt.Sprintf(`{"model_providers":[{"id":"alt","base_url":%q,"api_key":"alt-key"}],`+
		`"model_routes":[{"purpose":"main","provider":"alt","model":"routed-model"}]}`, h.aiBaseURL))

	h.dis.HandlePayload(context.Background(), groupAtMessage("MR1", "G1", "U1", "小明", "你好"))
	h.waitForSent(t, 1)
	h.mu.Lock()
	body := h.lastAIBody
	h.mu.Unlock()
	if body == nil {
		t.Fatal("no model request captured")
	}
	if got, _ := body["model"].(string); got != "routed-model" {
		t.Fatalf("model = %q, want routed-model", got)
	}
}
