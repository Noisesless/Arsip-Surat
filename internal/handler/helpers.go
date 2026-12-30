package handler

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var safeSlugRe = regexp.MustCompile(`[^a-zA-Z0-9_\-]+`)
var safeFieldKeyRe = regexp.MustCompile(`[^a-z0-9_]+`)

func randomToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = safeSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "file"
	}
	if len(s) > 48 {
		s = s[:48]
	}
	return s
}

func normalizeFieldKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	s = safeFieldKeyRe.ReplaceAllString(s, "")
	s = strings.Trim(s, "_")
	return s
}

// saveUploadedFile validates extension, magic bytes, and size, writing with a randomized filename inside destDir.
func saveUploadedFile(file multipart.File, header *multipart.FileHeader, destDir string, allowedExts map[string]bool, maxBytes int64) (string, error) {
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !allowedExts[ext] {
		return "", fmt.Errorf("ekstensi file %q tidak diizinkan", ext)
	}
	if header.Size > maxBytes {
		return "", fmt.Errorf("ukuran file melebihi batas %d MB", maxBytes/(1024*1024))
	}

	// Sniff leading bytes to verify content matches allowed extension (SP-006).
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	if !matchesAllowedMagic(ext, head) {
		return "", fmt.Errorf("isi file tidak sesuai dengan format %s", ext)
	}

	tok, err := randomToken(6)
	if err != nil {
		return "", err
	}
	base := slugify(strings.TrimSuffix(filepath.Base(header.Filename), ext))
	filename := fmt.Sprintf("%s-%s-%s%s", time.Now().Format("20060102"), base, tok, ext)

	if err := os.MkdirAll(destDir, 0o750); err != nil {
		return "", err
	}
	target := filepath.Join(destDir, filename)
	if !isPathInside(destDir, target) {
		return "", fmt.Errorf("lokasi file tidak valid")
	}

	dst, err := os.Create(target)
	if err != nil {
		return "", err
	}
	defer dst.Close()

	reader := io.MultiReader(bytes.NewReader(head), file)
	written, err := io.Copy(dst, io.LimitReader(reader, maxBytes+1))
	if err != nil {
		_ = os.Remove(target)
		return "", err
	}
	if written > maxBytes {
		_ = os.Remove(target)
		return "", fmt.Errorf("ukuran file melebihi batas %d MB", maxBytes/(1024*1024))
	}
	return filename, nil
}

func matchesAllowedMagic(ext string, head []byte) bool {
	if len(head) == 0 {
		return false
	}
	ct := http.DetectContentType(head)
	switch ext {
	case ".pdf":
		return bytes.HasPrefix(head, []byte("%PDF-"))
	case ".png":
		return ct == "image/png"
	case ".jpg", ".jpeg":
		return ct == "image/jpeg"
	case ".webp":
		return ct == "image/webp" || (len(head) >= 12 && bytes.HasPrefix(head, []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")))
	case ".docx", ".xlsx":
		return len(head) >= 4 && head[0] == 'P' && head[1] == 'K' && (head[2] == 3 || head[2] == 5 || head[2] == 7)
	default:
		return false
	}
}

// sanitizeExcelCell neutralizes Excel/CSV formula injection prefixes (SP-006).
func sanitizeExcelCell(s string) string {
	if s == "" {
		return ""
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		// Allow plain negative numbers such as -123.
		if s[0] == '-' && len(s) > 1 && s[1] >= '0' && s[1] <= '9' {
			return s
		}
		if s == "-" {
			return s
		}
		return "'" + s
	default:
		return s
	}
}

// safeRedirectTarget returns a local relative path from Referer, preventing open redirects.
func safeRedirectTarget(r *http.Request, fallback string) string {
	ref := strings.TrimSpace(r.Referer())
	if ref == "" {
		return fallback
	}
	u, err := url.Parse(ref)
	if err != nil {
		return fallback
	}
	if u.Host != "" && !strings.EqualFold(u.Host, r.Host) {
		return fallback
	}
	if u.Path == "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return fallback
	}
	if u.RawQuery != "" {
		return u.Path + "?" + u.RawQuery
	}
	return u.Path
}

// isPathInside guards against path traversal.
func isPathInside(baseDir, targetPath string) bool {
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func safeRemoveFile(dir, filename string) {
	if filename == "" {
		return
	}
	clean := filepath.Base(filename)
	target := filepath.Join(dir, clean)
	if isPathInside(dir, target) {
		_ = os.Remove(target)
	}
}

func setFlash(w http.ResponseWriter, kind, msg string) {
	val := url.QueryEscape(kind + "|" + msg)
	http.SetCookie(w, &http.Cookie{
		Name:     "arsip_flash",
		Value:    val,
		Path:     "/",
		MaxAge:   30,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func readFlash(w http.ResponseWriter, r *http.Request) (string, string) {
	c, err := r.Cookie("arsip_flash")
	if err != nil || c.Value == "" {
		return "", ""
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "arsip_flash",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	decoded, err := url.QueryUnescape(c.Value)
	if err != nil {
		return "", ""
	}
	parts := strings.SplitN(decoded, "|", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return parts[0], parts[1]
}

func romanMonth(m time.Month) string {
	romans := []string{"", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}
	idx := int(m)
	if idx >= 1 && idx <= 12 {
		return romans[idx]
	}
	return ""
}

func formatIndonesianDate(dateStr string) string {
	dateStr = strings.TrimSpace(dateStr)
	if dateStr == "" {
		return ""
	}
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return dateStr
	}
	months := []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()], t.Year())
}

func parseInt64(s string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v
}

func formatLetterNumber(pattern, code string, seq int, t time.Time) string {
	if strings.TrimSpace(pattern) == "" {
		pattern = "{{kode}}/{{urut}}/{{bulan_romawi}}/{{tahun}}"
	}
	if strings.TrimSpace(code) == "" {
		code = "470"
	}
	r := strings.NewReplacer(
		"{{kode}}", code,
		"{{urut}}", fmt.Sprintf("%03d", seq),
		"{{urut_4}}", fmt.Sprintf("%04d", seq),
		"{{bulan}}", fmt.Sprintf("%02d", int(t.Month())),
		"{{bulan_romawi}}", romanMonth(t.Month()),
		"{{tahun}}", fmt.Sprintf("%d", t.Year()),
	)
	return r.Replace(pattern)
}

func queryInt(r *http.Request, key string, def int) int {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return def
	}
	return n
}

func csvEscape(s string) string {
	return strings.TrimSpace(s)
}

func isValidRole(role string) bool {
	return role == "admin" || role == "lurah" || role == "operator"
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	w.Header().Set("Content-Security-Policy", "object-src 'none'; base-uri 'self'; frame-ancestors 'self'")
}

func sanitizeDownloadName(name string) string {
	name = strings.ReplaceAll(name, `"`, "")
	name = strings.ReplaceAll(name, "\r", "")
	name = strings.ReplaceAll(name, "\n", "")
	return filepath.Base(name)
}

func resolvePaperSize(requested, fallback string) (code, cssSize, widthMM, heightMM, marginCSS string) {
	code = strings.ToUpper(strings.TrimSpace(requested))
	if code != "A4" && code != "F4" {
		code = strings.ToUpper(strings.TrimSpace(fallback))
	}
	switch code {
	case "F4":
		return "F4", "215mm 330mm", "215mm", "330mm", "15mm 18mm"
	default:
		return "A4", "210mm 297mm", "210mm", "297mm", "16mm 18mm"
	}
}
