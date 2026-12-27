package e2e

import (
	"context"
	"strings"
	"testing"

	"github.com/dynesshely/bot-harness/internal/qq"
)

// Two members with the same display name must stay distinct in the model
// request, and a later rename must keep the same short identity suffix.
func TestSharedContextSameNameAndRenameKeepDistinctTags(t *testing.T) {
	h := newHarness(t)
	h.apply(t, `{"context_mode":"shared","context_scope":"include_unaddressed","trigger_mode":"all_messages"}`)

	h.dis.HandlePayload(context.Background(), groupAtMessage("SN1", "G1", "U1", "小王", "我是甲"))
	h.waitForSent(t, 1)
	h.dis.HandlePayload(context.Background(), groupAtMessage("SN2", "G1", "U2", "小王", "我是乙"))
	h.waitForSent(t, 2)

	h.mu.Lock()
	body := h.lastAIBody
	h.mu.Unlock()
	raw, _ := body["messages"].([]any)
	var all strings.Builder
	for _, item := range raw {
		m, _ := item.(map[string]any)
		all.WriteString(contentText(m) + "\n")
	}
	got := all.String()
	if !strings.Contains(got, "小王#"+qq.StableKey("U1")+": 我是甲") {
		t.Fatalf("first member missing: %s", got)
	}
	if !strings.Contains(got, "小王#"+qq.StableKey("U2")+": 我是乙") {
		t.Fatalf("second same-name member missing: %s", got)
	}

	// Rename the first member; the prompt must use the new name with the same key.
	h.dis.HandlePayload(context.Background(), groupAtMessage("SN3", "G1", "U1", "老王", "我改名了"))
	h.waitForSent(t, 3)
	h.mu.Lock()
	body = h.lastAIBody
	h.mu.Unlock()
	raw, _ = body["messages"].([]any)
	all.Reset()
	for _, item := range raw {
		m, _ := item.(map[string]any)
		all.WriteString(contentText(m) + "\n")
	}
	if !strings.Contains(all.String(), "老王#"+qq.StableKey("U1")+": 我改名了") {
		t.Fatalf("renamed member should keep the same stable suffix: %s", all.String())
	}
}
