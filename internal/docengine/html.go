package docengine

import (
	"html"
	"regexp"
	"sort"
	"strings"
)

var (
	// Matches OpenSID style [kode_isian] tags (single bracket, no spaces inside).
	bracketPlaceholderRe = regexp.MustCompile(`\[\s*([a-zA-Z0-9_.\-]+)\s*\]`)
	// Security sanitizer patterns for HTML letter templates (SP-002).
	dangerousBlockRe = regexp.MustCompile(`(?is)<(?:script|iframe|object|embed|applet|meta|link|base|form)[^>]*>.*?</(?:script|iframe|object|embed|applet|meta|link|base|form)>`)
	dangerousVoidRe  = regexp.MustCompile(`(?is)<(?:script|iframe|object|embed|applet|meta|link|base|form)[^>]*?/?>`)
	eventAttrRe      = regexp.MustCompile(`(?i)\s+on[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)
	jsProtoAttrRe    = regexp.MustCompile(`(?i)(href|src|action|xlink:href)\s*=\s*(?:"\s*(?:javascript|vbscript|data\s*:\s*text/html)[^"]*"|'\s*(?:javascript|vbscript|data\s*:\s*text/html)[^']*'|[^\s>]*?(?:javascript|vbscript):[^\s>]*)`)
)

// SanitizeHTML strips dangerous HTML elements, event handlers, and scriptable URLs (SP-002).
func SanitizeHTML(raw string) string {
	return sanitizeTemplateHTML(raw)
}

func sanitizeTemplateHTML(raw string) string {
	clean := dangerousBlockRe.ReplaceAllString(raw, "")
	clean = dangerousVoidRe.ReplaceAllString(clean, "")
	clean = eventAttrRe.ReplaceAllString(clean, "")
	clean = jsProtoAttrRe.ReplaceAllString(clean, `$1="#"`)
	return clean
}

// NormalizeTagKey strips surrounding braces/brackets and lowercases the tag name.
func NormalizeTagKey(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "{{")
	s = strings.TrimSuffix(s, "}}")
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	return strings.ToLower(strings.TrimSpace(s))
}

// ExtractHTMLPlaceholders finds both {{key}} and [key] placeholders in an HTML template.
func ExtractHTMLPlaceholders(content string) []string {
	seen := make(map[string]struct{})
	for _, m := range placeholderRe.FindAllStringSubmatch(content, -1) {
		if len(m) >= 2 {
			k := NormalizeTagKey(m[1])
			if k != "" {
				seen[k] = struct{}{}
			}
		}
	}
	for _, m := range bracketPlaceholderRe.FindAllStringSubmatch(content, -1) {
		if len(m) >= 2 {
			k := NormalizeTagKey(m[1])
			if k != "" && !isIgnoredBracketTag(k) {
				seen[k] = struct{}{}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func isIgnoredBracketTag(k string) bool {
	switch k {
	case "qr_code", "qr_bsre", "qr_tte", "logo", "kode_desa":
		return false
	default:
		return false
	}
}

// RenderHTMLTemplate replaces both {{key}} and [key] (case-insensitive) placeholders
// with HTML-escaped values, preserving unprovided placeholders (for raw template preview).
func RenderHTMLTemplate(tpl string, values map[string]string) string {
	return renderHTML(tpl, values, false)
}

// RenderHTMLTemplateFilled replaces placeholders and clears/dashes any leftover empty
// bracket tags so official letters never print raw [nik_ibu] or [nik_ayah] tokens.
func RenderHTMLTemplateFilled(tpl string, values map[string]string) string {
	return renderHTML(tpl, values, true)
}

func renderHTML(tpl string, values map[string]string, replaceMissing bool) string {
	clean := sanitizeTemplateHTML(tpl)

	norm := make(map[string]string, len(values))
	for k, v := range values {
		norm[NormalizeTagKey(k)] = v
	}

	replaceVal := func(rawKey string) (string, bool) {
		k := NormalizeTagKey(rawKey)
		val, ok := norm[k]
		if !ok {
			return "", false
		}
		if replaceMissing && strings.TrimSpace(val) == "" {
			if k == "qr_code" || k == "qr_bsre" || k == "qr_tte" || k == "atas_nama" || strings.HasPrefix(k, "form_") {
				return "", true
			}
			return "-", true
		}
		// Allow line breaks in multiline values safely.
		esc := html.EscapeString(val)
		esc = strings.ReplaceAll(esc, "\r\n", "<br>")
		esc = strings.ReplaceAll(esc, "\n", "<br>")
		return esc, true
	}

	// 1. Replace {{key}}
	clean = placeholderRe.ReplaceAllStringFunc(clean, func(match string) string {
		sub := placeholderRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		if v, ok := replaceVal(sub[1]); ok {
			return v
		}
		if replaceMissing {
			return "-"
		}
		return match
	})

	// 2. Replace [key] (OpenSID style)
	clean = bracketPlaceholderRe.ReplaceAllStringFunc(clean, func(match string) string {
		sub := bracketPlaceholderRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		if v, ok := replaceVal(sub[1]); ok {
			return v
		}
		k := NormalizeTagKey(sub[1])
		// Clear unused QR/signature/optional form placeholders so print output looks clean.
		if k == "qr_code" || k == "qr_bsre" || k == "qr_tte" || k == "atas_nama" || strings.HasPrefix(k, "form_") {
			return ""
		}
		if replaceMissing {
			return "-"
		}
		return match
	})

	// 3. Clean nested OpenSID expression tags like [terbilang [form_jumlah...]] when filling.
	if replaceMissing {
		nestedRe := regexp.MustCompile(`\[[\w\s+\-.]+\]`)
		for i := 0; i < 3 && nestedRe.MatchString(clean); i++ {
			clean = nestedRe.ReplaceAllString(clean, "-")
		}
	}

	// 4. Normalize irregular OpenSID TinyMCE inline heights, mojibake nbsp,
	//    repeated <br> signature spacers, and wrap village+date onto one line.
	clean = normalizePrintLayout(clean)

	return clean
}

var (
	inlineHeightRe = regexp.MustCompile(`(?i)\bheight\s*:\s*[0-9.]+(?:px|pt|cm|mm)\s*;?`)
	multiBrRe      = regexp.MustCompile(`(?i)(?:<br\s*/?>\s*){3,}`)
	dateLineRe     = regexp.MustCompile(`(>[^<>{}\[\]]{2,45},\s+\d{1,2}\s+(?:Januari|Februari|Maret|April|Mei|Juni|Juli|Agustus|September|Oktober|November|Desember)\s+\d{4}\s*<)`)
	dupDesaRe      = regexp.MustCompile(`(?i)\b(Desa)\s+Desa\b`)
	dupKelRe       = regexp.MustCompile(`(?i)\b(Kelurahan)\s+Kelurahan\b`)
	dupKecRe       = regexp.MustCompile(`(?i)\b(Kecamatan|Kapanewon)\s+(?:Kecamatan|Kapanewon)\b`)
	dupKabRe       = regexp.MustCompile(`(?i)\b(Kabupaten|Kota)\s+(?:Kabupaten|Kota)\b`)
	dupProvRe      = regexp.MustCompile(`(?i)\b(Provinsi)\s+Provinsi\b`)
	leadingDashRe  = regexp.MustCompile(`(?i)(<td[^>]*>\s*)\s*-\s+([A-Za-z0-9])`)
	doubleSigGapRe = regexp.MustCompile(`(?is)(<tr[^>]*>\s*(?:<td[^>]*>\s*(?:&nbsp;|<span[^>]*class="sig-gap"[^>]*>\s*</span>|\s)*</td>\s*)+</tr>\s*){2,}`)
)

func normalizePrintLayout(h string) string {
	// Fix mojibake non-breaking space from legacy JSON exports.
	h = strings.ReplaceAll(h, "Â\u00a0", "&nbsp;")
	h = strings.ReplaceAll(h, "\u00a0", "&nbsp;")

	// Prevent duplicated administrative prefixes.
	h = dupDesaRe.ReplaceAllString(h, "$1")
	h = dupKelRe.ReplaceAllString(h, "$1")
	h = dupKecRe.ReplaceAllString(h, "$1")
	h = dupKabRe.ReplaceAllString(h, "$1")
	h = dupProvRe.ReplaceAllString(h, "$1")

	// Clean stray leading "- " when real text follows in the same table cell.
	h = leadingDashRe.ReplaceAllString(h, "$1$2")

	// Strip inconsistent inline pixel/pt heights from TinyMCE tables/rows/cells.
	h = inlineHeightRe.ReplaceAllString(h, "")

	// Standardize all 3+ consecutive <br> blocks into one uniform 56px signature gap.
	h = multiBrRe.ReplaceAllString(h, `<span class="sig-gap"></span>`)

	// Collapse stacked empty/spacer signature rows into a single uniform 56px spacer row.
	h = doubleSigGapRe.ReplaceAllString(h, `<tr><td colspan="5" class="sig-gap-cell"></td></tr>`)

	// Ensure multi-column signer labels directly followed by names get a uniform 56px gap.
	h = ensureSignerRowGap(h)

	// Keep "<Desa>, <DD> <Bulan> <YYYY>" strictly on one line.
	h = dateLineRe.ReplaceAllStringFunc(h, func(m string) string {
		inner := strings.TrimSpace(m[1 : len(m)-1])
		return `><span class="sig-date">` + inner + `</span><`
	})

	return h
}

func ensureSignerRowGap(h string) string {
	parts := strings.Split(h, "</tr>")
	if len(parts) < 2 {
		return h
	}
	for i := 0; i < len(parts)-1; i++ {
		curLower := strings.ToLower(parts[i])
		nextLower := strings.ToLower(parts[i+1])
		isLabel := strings.Contains(curLower, "yang memberi izin") ||
			strings.Contains(curLower, "yang diberi izin") ||
			strings.Contains(curLower, "pemberi kuasa") ||
			strings.Contains(curLower, "penerima kuasa") ||
			strings.Contains(curLower, "saksi i")
		nextIsGap := strings.Contains(nextLower, "sig-gap") || strings.TrimSpace(stripTags(parts[i+1])) == ""
		if isLabel && !nextIsGap {
			parts[i] = parts[i] + `</tr><tr><td colspan="5" class="sig-gap-cell"></td>`
		}
	}
	return strings.Join(parts, "</tr>")
}

func stripTags(s string) string {
	tagRe := regexp.MustCompile(`<[^>]*>`)
	return strings.ReplaceAll(tagRe.ReplaceAllString(s, ""), "&nbsp;", "")
}
