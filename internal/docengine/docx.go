package docengine

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	placeholderRe = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.\-]+)\s*\}\}`)
	xmlTextTagRe  = regexp.MustCompile(`(?s)<w:t(?:\s[^>]*)?>(.*?)</w:t>`)
)

// isTargetXML returns true for Word XML parts that can contain printable text.
func isTargetXML(name string) bool {
	if !strings.HasPrefix(name, "word/") || !strings.HasSuffix(name, ".xml") {
		return false
	}
	base := filepath.Base(name)
	if base == "document.xml" {
		return true
	}
	if strings.HasPrefix(base, "header") || strings.HasPrefix(base, "footer") {
		return true
	}
	return base == "footnotes.xml" || base == "endnotes.xml"
}

// ExtractPlaceholders inspects a .docx file and returns sorted unique placeholder keys.
// It concatenates adjacent <w:t> elements per paragraph so Word's split XML runs still match.
func ExtractPlaceholders(docxPath string) ([]string, error) {
	zr, err := zip.OpenReader(docxPath)
	if err != nil {
		return nil, fmt.Errorf("open docx: %w", err)
	}
	defer zr.Close()

	seen := make(map[string]struct{})
	for _, f := range zr.File {
		if !isTargetXML(f.Name) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 32*1024*1024))
		_ = rc.Close()
		if err != nil {
			return nil, err
		}

		merged := extractAllTextRuns(string(data))
		for _, m := range placeholderRe.FindAllStringSubmatch(merged, -1) {
			if len(m) >= 2 {
				key := strings.ToLower(strings.TrimSpace(m[1]))
				if key != "" {
					seen[key] = struct{}{}
				}
			}
		}
	}

	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, nil
}

// ReplacePlaceholders creates a new .docx at dstPath from srcPath with {{key}} replaced by values[key].
// It handles placeholders split across multiple <w:t> elements while preserving paragraph formatting.
func ReplacePlaceholders(srcPath, dstPath string, values map[string]string) error {
	norm := make(map[string]string, len(values))
	for k, v := range values {
		norm[strings.ToLower(strings.TrimSpace(k))] = v
	}

	zr, err := zip.OpenReader(srcPath)
	if err != nil {
		return fmt.Errorf("open template docx: %w", err)
	}
	defer zr.Close()

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o750); err != nil {
		return err
	}
	outFile, err := os.Create(dstPath)
	if err != nil {
		return fmt.Errorf("create output docx: %w", err)
	}
	defer outFile.Close()

	zw := zip.NewWriter(outFile)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			_ = zw.Close()
			return err
		}
		content, err := io.ReadAll(io.LimitReader(rc, 64*1024*1024))
		_ = rc.Close()
		if err != nil {
			_ = zw.Close()
			return err
		}

		if isTargetXML(f.Name) {
			content = []byte(replaceInWordXML(string(content), norm))
		}

		header := &zip.FileHeader{
			Name:   f.Name,
			Method: f.Method,
		}
		if header.Method == 0 {
			header.Method = zip.Deflate
		}
		w, err := zw.CreateHeader(header)
		if err != nil {
			_ = zw.Close()
			return err
		}
		if _, err := w.Write(content); err != nil {
			_ = zw.Close()
			return err
		}
	}

	if err := zw.Close(); err != nil {
		return err
	}
	return nil
}

// extractAllTextRuns decodes XML text inside <w:t> elements per <w:p> paragraph.
func extractAllTextRuns(xmlContent string) string {
	var b strings.Builder
	// Process paragraph by paragraph so tokens never bleed across paragraphs.
	parts := strings.Split(xmlContent, "</w:p>")
	for _, p := range parts {
		matches := xmlTextTagRe.FindAllStringSubmatch(p, -1)
		for _, m := range matches {
			if len(m) >= 2 {
				b.WriteString(unescapeXMLText(m[1]))
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

type textRunSpan struct {
	contentStart int
	contentEnd   int
	decoded      string
	fullStart    int
	fullEnd      int
	openTag      string
}

// replaceInWordXML replaces placeholders within each paragraph while handling split <w:t> runs.
func replaceInWordXML(xmlContent string, values map[string]string) string {
	pRe := regexp.MustCompile(`(?s)<w:p(?:\s[^>]*)?>.*?</w:p>`)
	return pRe.ReplaceAllStringFunc(xmlContent, func(paragraph string) string {
		return replaceInParagraph(paragraph, values)
	})
}

func replaceInParagraph(paragraph string, values map[string]string) string {
	locs := xmlTextTagRe.FindAllStringSubmatchIndex(paragraph, -1)
	if len(locs) == 0 {
		return paragraph
	}

	spans := make([]textRunSpan, 0, len(locs))
	var combined strings.Builder
	offsets := make([]int, 0, len(locs)+1)
	offsets = append(offsets, 0)

	for _, loc := range locs {
		fullStart, fullEnd := loc[0], loc[1]
		contentStart, contentEnd := loc[2], loc[3]
		openTag := paragraph[fullStart:contentStart]
		decoded := unescapeXMLText(paragraph[contentStart:contentEnd])
		spans = append(spans, textRunSpan{
			contentStart: contentStart,
			contentEnd:   contentEnd,
			decoded:      decoded,
			fullStart:    fullStart,
			fullEnd:      fullEnd,
			openTag:      openTag,
		})
		combined.WriteString(decoded)
		offsets = append(offsets, combined.Len())
	}

	fullText := combined.String()
	matches := placeholderRe.FindAllStringSubmatchIndex(fullText, -1)
	if len(matches) == 0 {
		return paragraph
	}

	// Copy decoded texts so we can mutate matched ranges across spans.
	texts := make([]string, len(spans))
	for i := range spans {
		texts[i] = spans[i].decoded
	}

	// Process matches from right to left so string indices stay valid.
	changed := false
	for i := len(matches) - 1; i >= 0; i-- {
		m := matches[i]
		mStart, mEnd := m[0], m[1]
		key := strings.ToLower(strings.TrimSpace(fullText[m[2]:m[3]]))
		replacement, ok := values[key]
		if !ok {
			continue
		}
		changed = true

		firstSpan, lastSpan := -1, -1
		for s := range spans {
			sEnd := offsets[s+1]
			if firstSpan == -1 && mStart < sEnd {
				firstSpan = s
			}
			if mEnd <= sEnd {
				lastSpan = s
				break
			}
		}
		if firstSpan == -1 || lastSpan == -1 {
			continue
		}

		if firstSpan == lastSpan {
			relStart := mStart - offsets[firstSpan]
			relEnd := mEnd - offsets[firstSpan]
			t := texts[firstSpan]
			texts[firstSpan] = t[:relStart] + replacement + t[relEnd:]
		} else {
			relStart := mStart - offsets[firstSpan]
			relEnd := mEnd - offsets[lastSpan]
			texts[firstSpan] = texts[firstSpan][:relStart] + replacement
			for mid := firstSpan + 1; mid < lastSpan; mid++ {
				texts[mid] = ""
			}
			texts[lastSpan] = texts[lastSpan][relEnd:]
		}
	}

	if !changed {
		return paragraph
	}

	var out strings.Builder
	cursor := 0
	for i, sp := range spans {
		out.WriteString(paragraph[cursor:sp.fullStart])
		openTag := ensurePreserveSpace(sp.openTag, texts[i])
		out.WriteString(openTag)
		out.WriteString(escapeXMLText(texts[i]))
		out.WriteString("</w:t>")
		cursor = sp.fullEnd
	}
	out.WriteString(paragraph[cursor:])
	return out.String()
}

func ensurePreserveSpace(openTag, text string) string {
	if text == "" {
		return openTag
	}
	if strings.Contains(openTag, "xml:space=") {
		return openTag
	}
	if strings.HasPrefix(text, " ") || strings.HasSuffix(text, " ") || strings.Contains(text, "  ") {
		return strings.TrimSuffix(openTag, ">") + ` xml:space="preserve">`
	}
	return openTag
}

func escapeXMLText(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func unescapeXMLText(s string) string {
	r := strings.NewReplacer(
		"&lt;", "<",
		"&gt;", ">",
		"&amp;", "&",
		"&quot;", `"`,
		"&apos;", "'",
	)
	return r.Replace(s)
}

// CreateSampleDocx builds a minimal valid .docx file containing sample placeholders.
// Useful for automated tests and downloadable starter template for village offices.
func CreateSampleDocx(dstPath, title, bodyText string) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o750); err != nil {
		return err
	}
	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	addFile := func(name, content string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(content))
		return err
	}

	contentTypes := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`

	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`

	var paragraphs strings.Builder
	paragraphs.WriteString(makeParagraph("PEMERINTAH KABUPATEN {{kabupaten}}", true, true))
	paragraphs.WriteString(makeParagraph("KECAMATAN {{kecamatan}}", true, true))
	paragraphs.WriteString(makeParagraph("KANTOR {{nama_desa}}", true, true))
	paragraphs.WriteString(makeParagraph("{{alamat_desa}}", false, true))
	paragraphs.WriteString(makeParagraph(" ", false, false))
	paragraphs.WriteString(makeParagraph(title, true, true))
	paragraphs.WriteString(makeParagraph("Nomor: {{nomor_surat}}", false, true))
	paragraphs.WriteString(makeParagraph(" ", false, false))
	for _, line := range strings.Split(bodyText, "\n") {
		paragraphs.WriteString(makeParagraph(line, false, false))
	}
	paragraphs.WriteString(makeParagraph(" ", false, false))
	paragraphs.WriteString(makeParagraph("{{nama_desa}}, {{tanggal_surat}}", false, false))
	paragraphs.WriteString(makeParagraph("Kepala {{nama_desa}}", false, false))
	paragraphs.WriteString(makeParagraph(" ", false, false))
	paragraphs.WriteString(makeParagraph("{{nama_kades}}", true, false))

	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>` + paragraphs.String() + `<w:sectPr/></w:body>
</w:document>`

	if err := addFile("[Content_Types].xml", contentTypes); err != nil {
		_ = zw.Close()
		return err
	}
	if err := addFile("_rels/.rels", rels); err != nil {
		_ = zw.Close()
		return err
	}
	if err := addFile("word/document.xml", docXML); err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}

func makeParagraph(text string, bold, center bool) string {
	var pPr strings.Builder
	if center {
		pPr.WriteString(`<w:pPr><w:jc w:val="center"/></w:pPr>`)
	}
	var rPr strings.Builder
	if bold {
		rPr.WriteString(`<w:rPr><w:b/></w:rPr>`)
	}
	return fmt.Sprintf(`<w:p>%s<w:r>%s<w:t xml:space="preserve">%s</w:t></w:r></w:p>`, pPr.String(), rPr.String(), escapeXMLText(text))
}
