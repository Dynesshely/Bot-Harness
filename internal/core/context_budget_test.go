package core

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dynesshely/bot-harness/internal/ai"
	"github.com/dynesshely/bot-harness/internal/settings"
)

func TestContextBudgetReservesToolsAndInlineImages(t *testing.T) {
	s := settings.Defaults()
	s.ContextMaxTokens = 10000
	s.ModelContextTokens = 10000
	s.MaxTokens = 1000
	s.VisionEnabled = true
	s.VisionMaxImages = 2
	in := &Inbound{MediaRefs: []MediaRef{
		{MediaID: "img1", Source: MediaSourceCurrent, Kind: "image"},
		{MediaID: "img2", Source: MediaSourceCurrent, Kind: "image"},
		{MediaID: "img3", Source: MediaSourceCurrent, Kind: "image"}, // beyond inline cap
		{MediaID: "quoted", Source: MediaSourceQuoted, Kind: "image"},
	}}
	base := contextBudgetForTurn(s, &Inbound{}, nil)
	withImages := contextBudgetForTurn(s, in, nil)
	if base-withImages != 2*inlineImageTokenReserve {
		t.Fatalf("image reserve = %d, want %d", base-withImages, 2*inlineImageTokenReserve)
	}
	defs := []ai.ToolDef{ai.NewToolDef("demo", strings.Repeat("说明", 50), json.RawMessage("{\"type\":\"object\"}"))}
	withTools := contextBudgetForTurn(s, in, defs)
	if toolDefsTokenEstimate(defs) <= 0 || withTools >= withImages {
		t.Fatalf("tool budget not applied: defs=%d withTools=%d withImages=%d", toolDefsTokenEstimate(defs), withTools, withImages)
	}
	s.VisionEnabled = false
	if got := contextBudgetForTurn(s, in, nil); got != base {
		t.Fatalf("disabled vision still reserves image budget: %d vs %d", got, base)
	}
}
