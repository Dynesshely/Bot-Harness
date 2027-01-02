package media

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dynesshely/bot-harness/internal/qq"
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create: %v", err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestExtractPlainAndHTML(t *testing.T) {
	got, err := ExtractDocumentText("notes.md", "text/markdown", []byte("# 标题\n\n正文"))
	if err != nil || !strings.Contains(got, "标题") || !strings.Contains(got, "正文") {
		t.Fatalf("md = %q err=%v", got, err)
	}
	got, err = ExtractDocumentText("page.html", "text/html", []byte("<html><body><h1>Hello</h1><p>world &amp; friends</p></body></html>"))
	if err != nil || !strings.Contains(got, "Hello") || !strings.Contains(got, "world & friends") {
		t.Fatalf("html = %q err=%v", got, err)
	}
}

func TestExtractDOCXAndXLSX(t *testing.T) {
	docx := zipBytes(t, map[string]string{
		"word/document.xml": "<w:document xmlns:w='http://schemas.openxmlformats.org/wordprocessingml/2006/main'><w:body><w:p><w:r><w:t>第一段</w:t></w:r></w:p><w:p><w:r><w:t>Second paragraph</w:t></w:r></w:p></w:body></w:document>",
	})
	got, err := ExtractDocumentText("report.docx", "", docx)
	if err != nil || !strings.Contains(got, "第一段") || !strings.Contains(got, "Second paragraph") {
		t.Fatalf("docx = %q err=%v", got, err)
	}

	xlsx := zipBytes(t, map[string]string{
		"xl/sharedStrings.xml":     "<sst xmlns='http://schemas.openxmlformats.org/spreadsheetml/2006/main'><si><t>名称</t></si><si><t>数量</t></si></sst>",
		"xl/worksheets/sheet1.xml": "<worksheet xmlns='http://schemas.openxmlformats.org/spreadsheetml/2006/main'><sheetData><row><c t='s'><v>0</v></c><c t='s'><v>1</v></c></row><row><c><v>42</v></c></row></sheetData></worksheet>",
	})
	got, err = ExtractDocumentText("data.xlsx", "", xlsx)
	if err != nil || !strings.Contains(got, "名称") || !strings.Contains(got, "数量") || !strings.Contains(got, "42") {
		t.Fatalf("xlsx = %q err=%v", got, err)
	}
}

func TestExtractPDFTextLayerNoOCR(t *testing.T) {
	pdf := []byte("%PDF-1.4\n1 0 obj<<>>stream\nBT (Hello PDF) Tj ET\nendstream endobj\n%%EOF")
	got, err := ExtractDocumentText("doc.pdf", "application/pdf", pdf)
	if err != nil || !strings.Contains(got, "Hello PDF") {
		t.Fatalf("pdf = %q err=%v", got, err)
	}
	if _, err := ExtractDocumentText("scan.pdf", "application/pdf", []byte("%PDF-1.4 no stream")); err != ErrNoExtractableText {
		t.Fatalf("scanned pdf error = %v, want ErrNoExtractableText", err)
	}
	if IsExtractableDocument("photo.jpg", "image/jpeg") {
		t.Fatal("image must not use document extractor")
	}
}

func TestIngestDocumentCachesAndExtracts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("会议纪要：下周三发布"))
	}))
	defer srv.Close()

	b := newTestBundle(t, srv.URL)
	got := b.Ingest(context.Background(), []qq.MessageAttachment{
		{URL: srv.URL + "/notes.txt", ContentType: "text/plain", Filename: "notes.txt"},
		{URL: srv.URL + "/voice", ContentType: "voice", ASRReferText: "大家明天十点开会"},
	})
	if len(got) != 2 {
		t.Fatalf("attachments = %+v", got)
	}
	if got[0].MediaID == "" || !strings.Contains(got[0].Text, "下周三发布") {
		t.Fatalf("document not extracted/cached: %+v", got[0])
	}
	if got[1].Kind != "voice" || got[1].ASRText != "大家明天十点开会" {
		t.Fatalf("voice ASR not preserved: %+v", got[1])
	}
}
