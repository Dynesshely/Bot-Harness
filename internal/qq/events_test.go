package qq

import (
	"strings"
	"testing"
)

func TestQuotedAttachmentsWalksMsgElements(t *testing.T) {
	event := &MessageEvent{
		// A quoted image lives in msg_elements, not in the top-level attachments.
		Attachments: []MessageAttachment{{URL: "https://cdn.example/current.png"}},
		MsgElements: []MsgElement{
			{
				Content:     "引用的话",
				Attachments: []MessageAttachment{{URL: "https://cdn.example/quoted.png"}},
				MsgElements: []MsgElement{{
					Attachments: []MessageAttachment{{URL: "https://cdn.example/merged.png"}},
				}},
			},
		},
	}
	got := event.QuotedAttachments()
	if len(got) != 2 {
		t.Fatalf("应展开两层 msg_elements，实际 %#v", got)
	}
	if got[0].URL != "https://cdn.example/quoted.png" || got[1].URL != "https://cdn.example/merged.png" {
		t.Fatalf("顺序或内容不对：%#v", got)
	}
}

func TestQuotedAttachmentsEmpty(t *testing.T) {
	if got := (*MessageEvent)(nil).QuotedAttachments(); got != nil {
		t.Fatalf("nil event 应返回 nil，实际 %#v", got)
	}
	if got := (&MessageEvent{Attachments: []MessageAttachment{{URL: "a"}}}).QuotedAttachments(); got != nil {
		t.Fatalf("顶层附件不算引用，实际 %#v", got)
	}
}

func TestQuotedTextExtractsAuthorAndContent(t *testing.T) {
	e := &MessageEvent{
		Content: "这是什么",
		MsgElements: []MsgElement{{
			Author:  User{Username: "小明", MemberOpenID: "U1"},
			Content: "被引用的原始内容",
		}},
	}
	if got := e.QuotedText(); !strings.Contains(got, "小明") || !strings.Contains(got, "被引用的原始内容") {
		t.Fatalf("quoted text = %q", got)
	}
	pure := &MessageEvent{Content: "", MsgElements: e.MsgElements, MessageScene: MessageScene{Ext: []string{"ref_msg_idx=REFIDX_1"}}}
	if got := pure.Text(); got != "" {
		t.Fatalf("pure quote must not leak into sender content, got %q", got)
	}
	if got := pure.QuotedText(); !strings.Contains(got, "小明") || !strings.Contains(got, "被引用的原始内容") {
		t.Fatalf("pure quote must be returned as quoted text, got %q", got)
	}
}
