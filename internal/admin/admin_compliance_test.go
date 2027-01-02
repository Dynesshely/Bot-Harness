package admin

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/dynesshely/bot-harness/internal/store"
)

func TestComplianceExportDeleteAndAudit(t *testing.T) {
	h := newAdminTestHarness(t)
	ctx := context.Background()
	conv := &store.Conversation{ID: "group:G-ADMIN-1:U-COMP", Scene: "group", GroupOpenID: adminTestGroup, MemberOpenID: "U-COMP"}
	if err := h.store.EnsureConversation(ctx, conv); err != nil {
		t.Fatalf("conv: %v", err)
	}
	if _, err := h.store.AppendMessageID(ctx, store.MessageInput{ConversationID: conv.ID, Role: "user", Content: "合规测试消息", Kind: store.KindDialogue, SpeakerOpenID: "U-COMP"}); err != nil {
		t.Fatalf("msg: %v", err)
	}
	if _, err := h.store.AddMemory(ctx, store.MemoryInput{Scope: store.MemoryMember, GroupOpenID: adminTestGroup, MemberOpenID: "U-COMP", Kind: "fact", Text: "合规测试记忆"}); err != nil {
		t.Fatalf("mem: %v", err)
	}

	exp := h.get(t, "/api/compliance/export?group_openid="+adminTestGroup+"&member_openid=U-COMP")
	if exp.status != http.StatusOK {
		t.Fatalf("export status = %d %s", exp.status, exp.body)
	}
	data := exp.data(t)
	if msgs, _ := data["messages"].([]any); len(msgs) != 1 {
		t.Fatalf("messages = %+v", data["messages"])
	}
	if mems, _ := data["memories"].([]any); len(mems) != 1 {
		t.Fatalf("memories = %+v", data["memories"])
	}

	// A viewer token cannot export or delete.
	created := h.post(t, "/api/tokens", map[string]any{"name": "viewer-data", "role": RoleViewer})
	if created.status != http.StatusOK {
		t.Fatalf("token create: %d %s", created.status, created.body)
	}
	plain, _ := created.data(t)["token"].(string)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/compliance/export?group_openid=" + adminTestGroup + "&member_openid=U-COMP"},
		{http.MethodPost, "/api/compliance/delete"},
	} {
		resp := h.request(t, tc.method, tc.path, map[string]any{}, func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer "+plain)
		})
		if resp.status != http.StatusForbidden {
			t.Fatalf("viewer %s %s = %d %s", tc.method, tc.path, resp.status, resp.body)
		}
	}

	// Deletion requires explicit confirm.
	bad := h.post(t, "/api/compliance/delete", map[string]any{"group_openid": adminTestGroup, "member_openid": "U-COMP"})
	if bad.status != http.StatusBadRequest {
		t.Fatalf("unconfirmed delete status = %d %s", bad.status, bad.body)
	}
	del := h.post(t, "/api/compliance/delete", map[string]any{
		"group_openid": adminTestGroup, "member_openid": "U-COMP", "confirm": true,
	})
	if del.status != http.StatusOK {
		t.Fatalf("delete status = %d %s", del.status, del.body)
	}
	deleted, _ := del.data(t)["deleted"].(map[string]any)
	if deleted["messages"].(float64) != 1 {
		t.Fatalf("deleted counts = %+v", deleted)
	}
	after := h.get(t, "/api/compliance/export?group_openid="+adminTestGroup+"&member_openid=U-COMP")
	if after.status != http.StatusOK {
		t.Fatalf("export after status = %d", after.status)
	}
	if msgs, _ := after.data(t)["messages"].([]any); len(msgs) != 0 {
		t.Fatalf("messages remain after delete: %+v", msgs)
	}

	// The deletion is audited (the require() middleware records mutations).
	audit := h.get(t, "/api/audit?action=/api/compliance/delete&limit=20")
	if audit.status != http.StatusOK {
		t.Fatalf("audit status = %d %s", audit.status, audit.body)
	}
	if !strings.Contains(string(audit.body), "/api/compliance/delete") {
		t.Fatalf("delete not audited: %s", audit.body)
	}
}
