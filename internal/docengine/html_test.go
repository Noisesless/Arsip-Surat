package docengine

import (
	"strings"
	"testing"
)

func TestRenderHTMLTemplateOpenSIDAndMustache(t *testing.T) {
	tpl := `<p>Nama: [NAma], NIK: {{nik}}, Keperluan: [Form_keperluaN]</p><script>alert(1)</script>`
	out := RenderHTMLTemplate(tpl, map[string]string{
		"nama":           "Budi <script>",
		"nik":            "3301010101900001",
		"form_keperluan": "Uji\nCoba",
	})

	if strings.Contains(strings.ToLower(out), "<script>") {
		t.Fatalf("expected script tags stripped/escaped, got: %s", out)
	}
	if !strings.Contains(out, "Budi &lt;script&gt;") {
		t.Fatalf("expected escaped citizen name, got: %s", out)
	}
	if !strings.Contains(out, "3301010101900001") {
		t.Fatalf("expected mustache nik replaced, got: %s", out)
	}
	if !strings.Contains(out, "Uji<br>Coba") {
		t.Fatalf("expected newline converted to <br>, got: %s", out)
	}
}

func TestRenderHTMLTemplateFilledReplacesMissingTags(t *testing.T) {
	tpl := `<p>Ibu: [nik_ibu], Ayah: [nik_ayah], Kosong: {{lainnya}}, QR: [qr_code]</p>`
	out := RenderHTMLTemplateFilled(tpl, map[string]string{
		"nik_ibu": "",
	})
	if strings.Contains(out, "[") || strings.Contains(out, "{{") {
		t.Fatalf("expected no raw placeholders left, got: %s", out)
	}
	if !strings.Contains(out, "Ibu: -") || !strings.Contains(out, "Ayah: -") || !strings.Contains(out, "Kosong: -") {
		t.Fatalf("expected missing values replaced with '-', got: %s", out)
	}
}

func TestSanitizeTemplateHTMLBlocksXSS(t *testing.T) {
	tpl := `<p onclick="alert(1)">OK</p><img src="x" onerror="alert(2)"><iframe src="evil"></iframe><a href="javascript:alert(3)">link</a>`
	out := RenderHTMLTemplateFilled(tpl, map[string]string{})
	lower := strings.ToLower(out)
	for _, bad := range []string{"onclick", "onerror", "<iframe", "javascript:"} {
		if strings.Contains(lower, bad) {
			t.Fatalf("expected %q stripped from output: %s", bad, out)
		}
	}
}
