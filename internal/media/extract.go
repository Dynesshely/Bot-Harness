package media

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/xml"
	"errors"
	"html"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrUnsupportedDocument means the file type has no local text extractor.
var ErrUnsupportedDocument = errors.New("media: unsupported document type")

// ErrNoExtractableText means a supported container had no text layer (for
// example a scanned PDF). OCR is deliberately out of scope.
var ErrNoExtractableText = errors.New("media: no extractable text (OCR not supported)")

// MaxExtractedChars bounds the text stored on one attachment.
const MaxExtractedChars = 6000

// IsExtractableDocument reports whether filename/contentType has a local
// text extractor. No external service or OCR is involved.
func IsExtractableDocument(filename, contentType string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	switch ext {
	case ".txt", ".md", ".markdown", ".csv", ".tsv", ".json", ".log", ".yaml", ".yml",
		".xml", ".html", ".htm", ".ini", ".conf", ".toml", ".docx", ".xlsx", ".pdf":
		return true
	}
	ct := strings.ToLower(strings.TrimSpace(contentType))
	return strings.HasPrefix(ct, "text/") || ct == "application/json" || ct == "application/pdf" ||
		ct == "application/vnd.openxmlformats-officedocument.wordprocessingml.document" ||
		ct == "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
}

// ExtractDocumentText extracts the text layer of common documents without OCR.
func ExtractDocumentText(filename, contentType string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", ErrNoExtractableText
	}
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	ct := strings.ToLower(strings.TrimSpace(contentType))
	var (
		text string
		err  error
	)
	switch {
	case ext == ".docx" || strings.Contains(ct, "wordprocessingml"):
		text, err = extractDOCX(data)
	case ext == ".xlsx" || strings.Contains(ct, "spreadsheetml"):
		text, err = extractXLSX(data)
	case ext == ".pdf" || ct == "application/pdf":
		text, err = extractPDF(data)
	case ext == ".html" || ext == ".htm" || ct == "text/html":
		text = stripHTML(string(data))
	default:
		if ext == "" && ct != "" && !strings.HasPrefix(ct, "text/") && ct != "application/json" &&
			ct != "application/xml" && !strings.Contains(ct, "json") && !strings.Contains(ct, "xml") {
			return "", ErrUnsupportedDocument
		}
		if !utf8.Valid(data) {
			data = []byte(strings.ToValidUTF8(string(data), "�"))
		}
		text = string(data)
	}
	if err != nil {
		return "", err
	}
	text = normalizeExtracted(text)
	if text == "" {
		return "", ErrNoExtractableText
	}
	runes := []rune(text)
	if len(runes) > MaxExtractedChars {
		text = string(runes[:MaxExtractedChars]) + "\n…（文档内容过长已截断）"
	}
	return text, nil
}

var htmlTagRE = regexp.MustCompile("(?s)<script[^>]*>.*?</script>|<style[^>]*>.*?</style>|<[^>]+>")

func stripHTML(s string) string {
	s = htmlTagRE.ReplaceAllString(s, " ")
	return html.UnescapeString(s)
}

func normalizeExtracted(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			blank++
			if blank > 1 {
				continue
			}
		} else {
			blank = 0
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func zipFile(data []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, 8<<20))
		}
	}
	return nil, ErrNoExtractableText
}

func extractDOCX(data []byte) (string, error) {
	xmlData, err := zipFile(data, "word/document.xml")
	if err != nil {
		return "", err
	}
	dec := xml.NewDecoder(bytes.NewReader(xmlData))
	var b strings.Builder
	inText := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				b.WriteByte('\t')
			case "br", "cr":
				b.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				b.WriteByte('\n')
			case "tc":
				b.WriteByte('\t')
			case "tr":
				b.WriteByte('\n')
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
	}
	return b.String(), nil
}

func extractXLSX(data []byte) (string, error) {
	shared := []string{}
	if raw, err := zipFile(data, "xl/sharedStrings.xml"); err == nil {
		dec := xml.NewDecoder(bytes.NewReader(raw))
		var cur strings.Builder
		inT := false
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "si" {
					cur.Reset()
				}
				if t.Name.Local == "t" {
					inT = true
				}
			case xml.EndElement:
				if t.Name.Local == "t" {
					inT = false
				}
				if t.Name.Local == "si" {
					shared = append(shared, cur.String())
				}
			case xml.CharData:
				if inT {
					cur.Write(t)
				}
			}
		}
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "xl/worksheets/sheet") || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(rc, 4<<20))
		_ = rc.Close()
		b.WriteString("\n[" + f.Name + "]\n")
		dec := xml.NewDecoder(bytes.NewReader(raw))
		row := []string{}
		cellType := ""
		var val strings.Builder
		inV := false
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "row":
					row = row[:0]
				case "c":
					cellType = ""
					for _, a := range t.Attr {
						if a.Name.Local == "t" {
							cellType = a.Value
						}
					}
					val.Reset()
				case "v":
					inV = true
				}
			case xml.EndElement:
				switch t.Name.Local {
				case "v":
					inV = false
					text := val.String()
					if cellType == "s" {
						if idx, err := strconv.Atoi(strings.TrimSpace(text)); err == nil && idx >= 0 && idx < len(shared) {
							text = shared[idx]
						}
					}
					row = append(row, text)
				case "row":
					b.WriteString(strings.Join(row, "\t"))
					b.WriteByte('\n')
				}
			case xml.CharData:
				if inV {
					val.Write(t)
				}
			}
		}
	}
	return b.String(), nil
}

func extractPDF(data []byte) (string, error) {
	var b strings.Builder
	for i := 0; i < len(data); {
		idx := bytes.Index(data[i:], []byte("stream"))
		if idx < 0 {
			break
		}
		start := i + idx + len("stream")
		if start < len(data) && data[start] == '\r' {
			start++
		}
		if start < len(data) && data[start] == '\n' {
			start++
		}
		end := bytes.Index(data[start:], []byte("endstream"))
		if end < 0 {
			break
		}
		chunk := data[start : start+end]
		i = start + end + len("endstream")
		if zr, err := zlib.NewReader(bytes.NewReader(chunk)); err == nil {
			if raw, err := io.ReadAll(io.LimitReader(zr, 4<<20)); err == nil {
				chunk = raw
			}
			_ = zr.Close()
		}
		for _, s := range pdfStrings(chunk) {
			b.WriteString(s)
			b.WriteByte(' ')
		}
	}
	text := strings.TrimSpace(b.String())
	if text == "" {
		return "", ErrNoExtractableText
	}
	return text, nil
}

func pdfStrings(chunk []byte) []string {
	var out []string
	for i := 0; i < len(chunk); i++ {
		if chunk[i] != '(' {
			continue
		}
		depth := 1
		var b strings.Builder
		j := i + 1
		for ; j < len(chunk) && depth > 0; j++ {
			c := chunk[j]
			if c == '\\' && j+1 < len(chunk) {
				b.WriteByte(c)
				j++
				b.WriteByte(chunk[j])
				continue
			}
			if c == '(' {
				depth++
			} else if c == ')' {
				depth--
				if depth == 0 {
					break
				}
			}
			b.WriteByte(c)
		}
		if depth == 0 {
			out = append(out, decodePDFString(b.String()))
		}
		i = j
	}
	return out
}

func decodePDFString(raw string) string {
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		i++
		if i >= len(raw) {
			break
		}
		switch raw[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		default:
			b.WriteByte(raw[i])
		}
	}
	return b.String()
}
