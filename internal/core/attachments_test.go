package core

import (
	"strings"
	"testing"

	"github.com/dynesshely/bot-harness/internal/store"
)

func TestAnnotateAttachmentsVoiceAndDocument(t *testing.T) {
	atts := []store.Attachment{
		{Kind: "voice", ContentType: "voice", ASRText: "明天十点开会"},
		{Kind: "file", Filename: "notes.txt", ContentType: "text/plain", Text: "会议纪要正文"},
		{Kind: "file", Filename: "scan.pdf", ContentType: "application/pdf"},
	}
	got := annotateAttachments("请看附件", atts)
	if !strings.Contains(got, "[语音转写] 明天十点开会") {
		t.Fatalf("voice transcript missing: %q", got)
	}
	if !strings.Contains(got, "[文档 notes.txt]") || !strings.Contains(got, "会议纪要正文") {
		t.Fatalf("document text missing: %q", got)
	}
	if !strings.Contains(got, "[文件 scan.pdf（application/pdf）]") {
		t.Fatalf("unreadable document placeholder missing: %q", got)
	}
}

func TestAnnotateHistoryKeepsAttachmentText(t *testing.T) {
	history := []store.Message{
		{
			Role: "user", Content: "上一条", Speaker: "小明#abc",
			Attachments: []store.Attachment{
				{Kind: "image", MediaID: "img1"},
				{Kind: "voice", ASRText: "昨天说的那个"},
				{Kind: "file", Filename: "spec.md", Text: "需求文档内容"},
			},
		},
	}
	got := annotateHistory(history)
	if len(got) != 1 {
		t.Fatalf("history = %+v", got)
	}
	content := got[0].Content
	for _, want := range []string{"[图片 #img1]", "[语音转写] 昨天说的那个", "[文档 spec.md]", "需求文档内容"} {
		if !strings.Contains(content, want) {
			t.Fatalf("history annotation missing %q: %q", want, content)
		}
	}
	if history[0].Content != "上一条" {
		t.Fatal("annotateHistory must not mutate the stored message")
	}
}
