package docengine

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractAndReplaceDocx(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "template.docx")
	dst := filepath.Join(dir, "out.docx")

	body := "Nama: {{nama}}\nNIK: {{nik}}\nKeperluan: {{keperluan}}"
	if err := CreateSampleDocx(src, "SURAT UJI", body); err != nil {
		t.Fatalf("CreateSampleDocx: %v", err)
	}

	keys, err := ExtractPlaceholders(src)
	if err != nil {
		t.Fatalf("ExtractPlaceholders: %v", err)
	}
	found := map[string]bool{}
	for _, k := range keys {
		found[k] = true
	}
	for _, want := range []string{"nama", "nik", "keperluan", "nomor_surat"} {
		if !found[want] {
			t.Errorf("expected placeholder %q in %v", want, keys)
		}
	}

	err = ReplacePlaceholders(src, dst, map[string]string{
		"nama":        "Budi Santoso",
		"nik":         "3301010101900001",
		"keperluan":   "Administrasi Bank",
		"nomor_surat": "470/001/XII/2026",
	})
	if err != nil {
		t.Fatalf("ReplacePlaceholders: %v", err)
	}

	remaining, err := ExtractPlaceholders(dst)
	if err != nil {
		t.Fatalf("ExtractPlaceholders(dst): %v", err)
	}
	for _, k := range remaining {
		if k == "nama" || k == "nik" || k == "keperluan" || k == "nomor_surat" {
			t.Errorf("placeholder %q was not replaced", k)
		}
	}
}

func TestReplaceSplitXMLRuns(t *testing.T) {
	paragraph := `<w:p><w:r><w:t>Halo {{na</w:t></w:r><w:r><w:t>ma}}, NIK </w:t></w:r><w:r><w:t>{{nik}}</w:t></w:r></w:p>`
	got := replaceInWordXML(paragraph, map[string]string{
		"nama": "Siti Aminah",
		"nik":  "3301010202950002",
	})
	if !strings.Contains(got, "Siti Aminah") || !strings.Contains(got, "3301010202950002") {
		t.Fatalf("split run replacement failed: %s", got)
	}
	if strings.Contains(got, "{{") {
		t.Fatalf("unreplaced braces left behind: %s", got)
	}
}
