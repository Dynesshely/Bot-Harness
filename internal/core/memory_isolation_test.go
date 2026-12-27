package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/dynesshely/bot-harness/internal/store"
	"github.com/dynesshely/bot-harness/internal/tools"
)

func TestRememberGroupScopeInC2CSavesAsMemberMemory(t *testing.T) {
	s, err := store.Open(t.TempDir() + "/mem.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = s.Close() }()
	tool := &rememberTool{st: s}
	res, err := tool.Run(context.Background(), json.RawMessage(`{"text":"我喜欢喝美式","scope":"group"}`), &tools.Env{IsGroup: false, MemberOpenID: "U1"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Text == "" {
		t.Fatal("expected a confirmation text")
	}
	memberRows, err := s.ListMemories(context.Background(), store.MemoryMember, "", "U1", 10, 0)
	if err != nil || len(memberRows) != 1 || memberRows[0].Text != "我喜欢喝美式" {
		t.Fatalf("expected one member memory, got %#v (err=%v)", memberRows, err)
	}
	groupRows, err := s.ListMemories(context.Background(), store.MemoryGroup, "", "", 10, 0)
	if err != nil || len(groupRows) != 0 {
		t.Fatalf("C2C must not create empty-group memories, got %#v (err=%v)", groupRows, err)
	}
}
