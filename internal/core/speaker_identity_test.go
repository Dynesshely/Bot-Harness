package core

import (
	"strings"
	"testing"

	"github.com/dynesshely/bot-harness/internal/qq"
	"github.com/dynesshely/bot-harness/internal/store"
)

func TestSpeakerTagsDistinguishSameNameAndTrackRenames(t *testing.T) {
	a := stableSpeakerTag("小王", "OPENID_A")
	b := stableSpeakerTag("小王", "OPENID_B")
	if a == b {
		t.Fatalf("different openids with the same name must differ: %q", a)
	}
	renamed := stableSpeakerTag("老王", "OPENID_A")
	if !strings.HasSuffix(a, "#"+qq.StableKey("OPENID_A")) || !strings.HasSuffix(renamed, "#"+qq.StableKey("OPENID_A")) {
		t.Fatalf("rename must keep the stable suffix: %q vs %q", a, renamed)
	}
}

func TestBuildChatMessagesStripsLegacyC2Prefix(t *testing.T) {
	history := []store.Message{{
		Role: "user", Content: "阿澈：我明天请假", Speaker: "阿澈", SpeakerOpenID: "U1", Kind: store.KindDialogue,
	}}
	msgs := BuildChatMessages("sys", history, "好", 10000)
	if len(msgs) != 3 {
		t.Fatalf("messages = %#v", msgs)
	}
	got := msgs[1].Content
	if strings.Count(got, "阿澈") != 1 || !strings.Contains(got, "我明天请假") {
		t.Fatalf("legacy prefix should be replaced by the tag, got %q", got)
	}
}

func TestBuildChatMessagesMarksOtherBots(t *testing.T) {
	history := []store.Message{{
		Role: "user", Content: "我在", Speaker: "别的bot", SpeakerOpenID: "BOT2", Kind: store.KindObservedBot,
	}}
	msgs := BuildChatMessages("sys", history, "好", 10000)
	if !strings.Contains(msgs[1].Content, "[BOT]") {
		t.Fatalf("other bot should carry [BOT], got %q", msgs[1].Content)
	}
}

func TestCurrentSpeakerBlockAndMentions(t *testing.T) {
	in := &Inbound{Scene: "group", GroupOpenID: "G1", MemberOpenID: "U1", MemberName: "阿澈"}
	block := currentSpeakerBlock(in)
	if !strings.Contains(block, "当前发言人") || !strings.Contains(block, "阿澈#"+qq.StableKey("U1")) {
		t.Fatalf("current speaker block = %q", block)
	}
	mentions := []qq.User{{Username: "小明", MemberOpenID: "U2"}, {Username: "别的bot", MemberOpenID: "B2", Bot: true}}
	got := mentionBlock(mentions)
	if !strings.Contains(got, "@小明#"+qq.StableKey("U2")) || !strings.Contains(got, "@[BOT] 别的bot#"+qq.StableKey("B2")) {
		t.Fatalf("mention block = %q", got)
	}
}
func TestRenderHistoryMessageCarriesQuoteAndMentions(t *testing.T) {
	m := store.Message{
		Role: "user", Content: "那文件呢", Speaker: "小明", SpeakerOpenID: "U1",
		Kind: store.KindObserved, CreatedAt: "2026-12-27T10:00:00+08:00",
		QuotedText: "小红#" + qq.StableKey("U2") + "：明天发你",
		Mentions:   "[提及：@小明#" + qq.StableKey("U1") + "]",
	}
	role, got := renderHistoryMessage(m)
	if role != "user" {
		t.Fatalf("role = %q", role)
	}
	for _, want := range []string{
		"小明#" + qq.StableKey("U1"),
		"↳ 引用：小红#" + qq.StableKey("U2") + "：明天发你",
		"[提及：@小明#" + qq.StableKey("U1") + "]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("history line missing %q: %q", want, got)
		}
	}
}
