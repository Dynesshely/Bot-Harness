package e2e

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dynesshely/bot-harness/internal/core"
	"github.com/dynesshely/bot-harness/internal/qq"
	"github.com/dynesshely/bot-harness/internal/store"
)

func TestQuotedTextReachesModel(t *testing.T) {
	h := newHarness(t)
	p := groupAtMessage("QT1", "G1", "U1", "小明", "这是什么")
	var d map[string]any
	if err := json.Unmarshal(p.D, &d); err != nil {
		t.Fatal(err)
	}
	d["msg_elements"] = []any{map[string]any{
		"author":  map[string]any{"username": "小红", "member_openid": "U2"},
		"content": "被引用的原始内容",
	}}
	p.D, _ = json.Marshal(d)

	h.dis.HandlePayload(context.Background(), p)
	h.waitForSent(t, 1)
	h.mu.Lock()
	body := h.lastAIBody
	h.mu.Unlock()
	msgs, _ := body["messages"].([]any)
	var user string
	for _, raw := range msgs {
		m, _ := raw.(map[string]any)
		if m["role"] == "user" {
			user, _ = m["content"].(string)
		}
	}
	if !strings.Contains(user, "引用消息") || !strings.Contains(user, "被引用的原始内容") {
		t.Fatalf("quoted text missing from model input: %q", user)
	}
}
func TestPureQuoteDoesNotBecomeSenderContent(t *testing.T) {
	h := newHarness(t)
	p := groupAtMessage("QT2", "G1", "U1", "小明", "")
	var d map[string]any
	if err := json.Unmarshal(p.D, &d); err != nil {
		t.Fatal(err)
	}
	d["msg_elements"] = []any{map[string]any{
		"author":  map[string]any{"username": "小红", "member_openid": "U2"},
		"content": "被引用的原始内容",
	}}
	d["message_scene"] = map[string]any{"ext": []string{"ref_msg_idx=REFIDX_Q2", "msg_idx=REFIDX_M2"}}
	p.D, _ = json.Marshal(d)
	h.dis.HandlePayload(context.Background(), p)
	h.waitForSent(t, 1)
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
	if !strings.Contains(got, "被引用的原始内容") {
		t.Fatalf("quote text must still reach the model: %s", got)
	}
	if !strings.Contains(got, "小红#"+qq.StableKey("U2")) {
		t.Fatalf("quoted author should carry a stable tag: %s", got)
	}
	if !strings.Contains(got, "小明#"+qq.StableKey("U1")+": [仅引用消息]") {
		t.Fatalf("current speaker should be labelled and not replaced by the quote: %s", got)
	}
	convID := core.EncodeConversationID("group:G1:U1")
	rows, err := h.st.RecentMessages(context.Background(), convID, 10, true)
	if err != nil {
		t.Fatal(err)
	}
	var quotedRow *store.Message
	for _, r := range rows {
		if r.Role == "user" {
			rr := r
			quotedRow = &rr
			if strings.Contains(r.Content, "被引用的原始内容") {
				t.Fatalf("quoted text must not be stored as the sender's content: %#v", r)
			}
		}
	}
	if quotedRow == nil || quotedRow.MsgID != "QT2" || !strings.Contains(quotedRow.QuotedText, "被引用的原始内容") {
		t.Fatalf("quote context must be persisted separately: %#v", quotedRow)
	}
	// The next turn's history must still carry the quote relation as a line
	// under the sender, with the quoted author's stable tag.
	p2 := groupAtMessage("QT3", "G1", "U1", "小明", "那我等你回复")
	h.dis.HandlePayload(context.Background(), p2)
	h.waitForSent(t, 2)
	h.mu.Lock()
	body2 := h.lastAIBody
	h.mu.Unlock()
	raw2, _ := body2["messages"].([]any)
	var all2 strings.Builder
	for _, item := range raw2 {
		m, _ := item.(map[string]any)
		all2.WriteString(contentText(m) + "\n")
	}
	if !strings.Contains(all2.String(), "↳ 引用：小红#"+qq.StableKey("U2")) {
		t.Fatalf("history lost the persisted quote attribution: %s", all2.String())
	}
}

func TestMentionsReachModelWithStableTags(t *testing.T) {
	h := newHarness(t)
	p := groupAtMessage("MT1", "G1", "U1", "小明", "<@U2> 看一下")
	var d map[string]any
	if err := json.Unmarshal(p.D, &d); err != nil {
		t.Fatal(err)
	}
	d["mentions"] = []any{map[string]any{"username": "小红", "member_openid": "U2"}}
	p.D, _ = json.Marshal(d)
	h.dis.HandlePayload(context.Background(), p)
	h.waitForSent(t, 1)
	h.mu.Lock()
	body := h.lastAIBody
	h.mu.Unlock()
	raw, _ := body["messages"].([]any)
	var all strings.Builder
	for _, item := range raw {
		m, _ := item.(map[string]any)
		all.WriteString(contentText(m) + "\n")
	}
	if !strings.Contains(all.String(), "[提及：@小红#"+qq.StableKey("U2")+"]") {
		t.Fatalf("mention target missing from model input: %s", all.String())
	}
}
