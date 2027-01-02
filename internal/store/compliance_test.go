package store

import (
	"context"
	"testing"
	"time"
)

func complianceTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir() + "/compliance.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestComplianceExportAndDeleteByMember(t *testing.T) {
	s := complianceTestStore(t)
	ctx := context.Background()
	a := &Conversation{ID: "group:G1:U1", Scene: "group", GroupOpenID: "G1", MemberOpenID: "U1"}
	b := &Conversation{ID: "group:G1:U2", Scene: "group", GroupOpenID: "G1", MemberOpenID: "U2"}
	if err := s.EnsureConversation(ctx, a); err != nil {
		t.Fatalf("a: %v", err)
	}
	if err := s.EnsureConversation(ctx, b); err != nil {
		t.Fatalf("b: %v", err)
	}
	for _, conv := range []string{a.ID, b.ID} {
		if _, err := s.AppendMessageID(ctx, MessageInput{ConversationID: conv, Role: "user", Content: "hello " + conv, Kind: KindDialogue, SpeakerOpenID: "U1"}); err != nil {
			t.Fatalf("message: %v", err)
		}
	}
	if _, err := s.AddMemory(ctx, MemoryInput{Scope: MemoryMember, GroupOpenID: "G1", MemberOpenID: "U1", Kind: "fact", Text: "U1 喜欢猫"}); err != nil {
		t.Fatalf("memory U1: %v", err)
	}
	if _, err := s.AddMemory(ctx, MemoryInput{Scope: MemoryMember, GroupOpenID: "G1", MemberOpenID: "U2", Kind: "fact", Text: "U2 喜欢狗"}); err != nil {
		t.Fatalf("memory U2: %v", err)
	}

	export, err := s.ExportComplianceData(ctx, ComplianceTarget{GroupOpenID: "G1", MemberOpenID: "U1"})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	msgs, _ := export["messages"].([]map[string]any)
	if len(msgs) != 1 {
		t.Fatalf("messages = %+v", export["messages"])
	}
	mems, _ := export["memories"].([]map[string]any)
	if len(mems) != 1 || mems[0]["text"] != "U1 喜欢猫" {
		t.Fatalf("memories leaked/missing: %+v", mems)
	}

	counts, err := s.DeleteComplianceData(ctx, ComplianceTarget{GroupOpenID: "G1", MemberOpenID: "U1"})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if counts["messages"] != 1 || counts["memories"] != 1 || counts["conversations"] != 1 {
		t.Fatalf("counts = %+v", counts)
	}
	// U2's data must remain.
	remaining, err := s.ExportComplianceData(ctx, ComplianceTarget{GroupOpenID: "G1", MemberOpenID: "U2"})
	if err != nil {
		t.Fatalf("export U2: %v", err)
	}
	if got, _ := remaining["messages"].([]map[string]any); len(got) != 1 {
		t.Fatalf("U2 messages = %+v", remaining["messages"])
	}
	if got, _ := remaining["conversations"].([]map[string]any); len(got) != 1 {
		t.Fatalf("U2 conversations = %+v", remaining["conversations"])
	}
}

func TestComplianceTargetValidation(t *testing.T) {
	s := complianceTestStore(t)
	if _, err := s.ExportComplianceData(context.Background(), ComplianceTarget{}); err != ErrComplianceTargetRequired {
		t.Fatalf("empty target error = %v", err)
	}
}

func TestRetentionTimePrunes(t *testing.T) {
	s := complianceTestStore(t)
	ctx := context.Background()
	old := time.Now().AddDate(0, 0, -400).Format(time.RFC3339)
	now := time.Now().Format(time.RFC3339)
	if _, err := s.execContext(ctx, "INSERT INTO records (direction, content, created_at) VALUES (?, ?, ?)", "in", "old", old); err != nil {
		t.Fatal(err)
	}
	if _, err := s.execContext(ctx, "INSERT INTO records (direction, content, created_at) VALUES (?, ?, ?)", "in", "new", now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.execContext(ctx, "INSERT INTO tool_calls (tool, created_at) VALUES (?, ?)", "old", old); err != nil {
		t.Fatal(err)
	}
	if _, err := s.execContext(ctx, "INSERT INTO tool_calls (tool, created_at) VALUES (?, ?)", "new", now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.execContext(ctx, "INSERT INTO join_decisions (reason, created_at) VALUES (?, ?)", "old", old); err != nil {
		t.Fatal(err)
	}
	if _, err := s.execContext(ctx, "INSERT INTO join_decisions (reason, created_at) VALUES (?, ?)", "new", now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.execContext(ctx, "INSERT INTO admin_audit_logs (id, method, path, created_at) VALUES (?, ?, ?, ?)", "a-old", "POST", "/old", old); err != nil {
		t.Fatal(err)
	}
	if _, err := s.execContext(ctx, "INSERT INTO admin_audit_logs (id, method, path, created_at) VALUES (?, ?, ?, ?)", "a-new", "POST", "/new", now); err != nil {
		t.Fatal(err)
	}
	cutoff := time.Now().AddDate(0, 0, -30).Format(time.RFC3339)
	if n, err := s.PruneRecordsBefore(ctx, cutoff); err != nil || n != 1 {
		t.Fatalf("records prune = %d, %v", n, err)
	}
	if n, err := s.PruneToolCallsBefore(ctx, cutoff); err != nil || n != 1 {
		t.Fatalf("tool calls prune = %d, %v", n, err)
	}
	if n, err := s.PruneJoinDecisionsBefore(ctx, cutoff); err != nil || n != 1 {
		t.Fatalf("join decisions prune = %d, %v", n, err)
	}
	if n, err := s.PruneAdminAuditBefore(ctx, cutoff); err != nil || n != 1 {
		t.Fatalf("audit prune = %d, %v", n, err)
	}
}
