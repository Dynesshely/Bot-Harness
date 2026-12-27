package store

import (
	"context"
	"testing"

	"github.com/dynesshely/bot-harness/internal/qq"
)

func TestIdentityNamesRecordRenames(t *testing.T) {
	s, err := Open(t.TempDir() + "/identities.db")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = s.Close() }()
	ctx := context.Background()
	for _, name := range []string{"小明", "小明改名"} {
		if err := s.AppendMessage(ctx, MessageInput{
			ConversationID: "conv", Role: "user", Content: "hi",
			Speaker: name, SpeakerOpenID: "U1", Kind: KindDialogue,
		}); err != nil {
			t.Fatalf("append: %v", err)
		}
	}
	names, err := s.ListIdentityNames(ctx, qq.StableKey("U1"))
	if err != nil {
		t.Fatalf("names: %v", err)
	}
	if len(names) != 2 || names[0] != "小明" || names[1] != "小明改名" {
		t.Fatalf("identity names = %#v", names)
	}
}
