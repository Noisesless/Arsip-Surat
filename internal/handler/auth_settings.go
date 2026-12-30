package handler

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"arsip-surat/internal/model"
	"golang.org/x/crypto/bcrypt"
)

func (s *Server) handleBrandingFile(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("filename"))
	target := filepath.Join(s.cfg.BrandingDir, name)
	if !isPathInside(s.cfg.BrandingDir, target) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, target)
}

func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.currentAuth(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, r, "login.html", map[string]interface{}{
		"Title": "Masuk",
	})
}

func (s *Server) handleLoginCaptcha(w http.ResponseWriter, r *http.Request) {
	const charset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	const codeLen = 5
	buf := make([]byte, codeLen)
	for i := 0; i < codeLen; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			http.Error(w, "captcha error", http.StatusInternalServerError)
			return
		}
		buf[i] = charset[n.Int64()]
	}
	code := string(buf)

	cid, err := randomToken(16)
	if err != nil {
		http.Error(w, "captcha error", http.StatusInternalServerError)
		return
	}

	now := time.Now()
	s.captchaMu.Lock()
	for k, v := range s.captchas {
		if now.After(v.expiresAt) {
			delete(s.captchas, k)
		}
	}
	s.captchas[cid] = captchaEntry{code: code, expiresAt: now.Add(10 * time.Minute)}
	s.captchaMu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     "arsip_captcha",
		Value:    cid,
		Path:     "/login",
		MaxAge:   600,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.SecureCookie,
	})

	// High-contrast SVG captcha (100% offline, readable, crisp at any DPI).
	var svg strings.Builder
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="150" height="44" viewBox="0 0 150 44">`)
	svg.WriteString(`<rect width="150" height="44" rx="6" fill="#f1f5f9"/>`)
	// Subtle diagonal distraction lines
	for i := 0; i < 3; i++ {
		x1, _ := rand.Int(rand.Reader, big.NewInt(40))
		y1, _ := rand.Int(rand.Reader, big.NewInt(44))
		x2, _ := rand.Int(rand.Reader, big.NewInt(40))
		y2, _ := rand.Int(rand.Reader, big.NewInt(44))
		svg.WriteString(fmt.Sprintf(`<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#94a3b8" stroke-width="1.2" opacity="0.65"/>`,
			x1.Int64(), y1.Int64(), 110+x2.Int64(), y2.Int64()))
	}
	// Draw each character with slight rotation & spacing
	for i := 0; i < codeLen; i++ {
		rot, _ := rand.Int(rand.Reader, big.NewInt(19))
		angle := rot.Int64() - 9
		yOff, _ := rand.Int(rand.Reader, big.NewInt(5))
		x := 18 + i*26
		y := 28 + int(yOff.Int64()) - 2
		svg.WriteString(fmt.Sprintf(
			`<text x="%d" y="%d" font-family="ui-monospace,Consolas,monospace" font-size="22" font-weight="700" fill="#0f172a" transform="rotate(%d %d %d)">%c</text>`,
			x, y, angle, x+6, y-6, code[i],
		))
	}
	svg.WriteString(`</svg>`)

	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	_, _ = w.Write([]byte(svg.String()))
}

func (s *Server) verifyCaptcha(w http.ResponseWriter, r *http.Request, input string) bool {
	c, err := r.Cookie("arsip_captcha")
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return false
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "arsip_captcha",
		Value:    "",
		Path:     "/login",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	s.captchaMu.Lock()
	entry, ok := s.captchas[c.Value]
	delete(s.captchas, c.Value) // single-use
	s.captchaMu.Unlock()

	if !ok || time.Now().After(entry.expiresAt) {
		return false
	}
	got := strings.ToUpper(strings.TrimSpace(input))
	if len(got) != len(entry.code) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(entry.code)) == 1
}

func (s *Server) handleLoginSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		setFlash(w, "error", "Data masuk tidak valid.")
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	username := strings.ToLower(strings.TrimSpace(r.FormValue("username")))
	password := r.FormValue("password")
	captchaInput := r.FormValue("captcha")
	if username == "" || password == "" {
		setFlash(w, "error", "Username dan kata sandi wajib diisi.")
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	attemptKey := strings.Split(r.RemoteAddr, ":")[0] + "|" + username
	if s.isLoginLocked(attemptKey) {
		setFlash(w, "error", "Terlalu banyak percobaan gagal. Silakan tunggu beberapa menit.")
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	if !s.verifyCaptcha(w, r, captchaInput) {
		s.recordLoginFailure(attemptKey)
		setFlash(w, "error", "Kode keamanan tidak sesuai. Silakan ulangi.")
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	var u model.User
	var isActive int
	err := s.db.QueryRow(
		`SELECT id, username, full_name, role, password_hash, is_active FROM users WHERE username = ?`,
		username,
	).Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.PasswordHash, &isActive)
	if err != nil || isActive != 1 {
		s.recordLoginFailure(attemptKey)
		setFlash(w, "error", "Username atau kata sandi salah.")
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		s.recordLoginFailure(attemptKey)
		setFlash(w, "error", "Username atau kata sandi salah.")
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	s.clearLoginFailure(attemptKey)

	token, err := randomToken(32)
	if err != nil {
		http.Error(w, "Gagal membuat sesi", http.StatusInternalServerError)
		return
	}
	csrf, err := randomToken(24)
	if err != nil {
		http.Error(w, "Gagal membuat token keamanan", http.StatusInternalServerError)
		return
	}
	expiresAt := time.Now().Add(12 * time.Hour)
	_, err = s.db.Exec(
		`INSERT INTO sessions (token, user_id, csrf_token, expires_at) VALUES (?, ?, ?, ?)`,
		token, u.ID, csrf, expiresAt.Format(time.RFC3339),
	)
	if err != nil {
		http.Error(w, "Gagal menyimpan sesi", http.StatusInternalServerError)
		return
	}

	// Clean expired sessions opportunistically.
	_, _ = s.db.Exec(`DELETE FROM sessions WHERE expires_at < ?`, time.Now().Format(time.RFC3339))

	http.SetCookie(w, &http.Cookie{
		Name:     s.cfg.SessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.SecureCookie,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.cfg.SessionCookie); err == nil && c.Value != "" {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE token = ?`, c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     s.cfg.SessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.SecureCookie,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) handleProfilePage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "profile.html", map[string]interface{}{
		"Title": "Profil Akun",
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := getUser(r)
	oldPass := r.FormValue("old_password")
	newPass := r.FormValue("new_password")
	confirm := r.FormValue("confirm_password")

	if len(newPass) < 6 {
		setFlash(w, "error", "Kata sandi baru minimal 6 karakter.")
		http.Redirect(w, r, "/profile", http.StatusSeeOther)
		return
	}
	if newPass != confirm {
		setFlash(w, "error", "Konfirmasi kata sandi tidak cocok.")
		http.Redirect(w, r, "/profile", http.StatusSeeOther)
		return
	}

	var hash string
	if err := s.db.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, u.ID).Scan(&hash); err != nil {
		setFlash(w, "error", "Akun tidak ditemukan.")
		http.Redirect(w, r, "/profile", http.StatusSeeOther)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(oldPass)); err != nil {
		setFlash(w, "error", "Kata sandi lama tidak sesuai.")
		http.Redirect(w, r, "/profile", http.StatusSeeOther)
		return
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(newPass), bcrypt.DefaultCost)
	if err != nil {
		setFlash(w, "error", "Gagal mengenkripsi kata sandi.")
		http.Redirect(w, r, "/profile", http.StatusSeeOther)
		return
	}
	if _, err := s.db.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, string(newHash), u.ID); err != nil {
		setFlash(w, "error", "Gagal memperbarui kata sandi.")
		http.Redirect(w, r, "/profile", http.StatusSeeOther)
		return
	}
	// Revoke other active sessions for this user after password change (SP-008).
	if cur := getSession(r); cur != nil {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE user_id = ? AND token != ?`, u.ID, cur.Token)
	}
	setFlash(w, "success", "Kata sandi berhasil diperbarui.")
	http.Redirect(w, r, "/profile", http.StatusSeeOther)
}

func (s *Server) listOfficials() []model.Official {
	rows, err := s.db.Query(`SELECT id, name, title, nip, is_active, sort_order FROM officials ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []model.Official
	for rows.Next() {
		var o model.Official
		var active int
		if err := rows.Scan(&o.ID, &o.Name, &o.Title, &o.NIP, &active, &o.SortOrder); err == nil {
			o.IsActive = active == 1
			list = append(list, o)
		}
	}
	return list
}

func (s *Server) handleSettingsPage(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(`SELECT id, code, name, description FROM classifications ORDER BY code ASC`)
	var classes []model.Classification
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var c model.Classification
			if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.Description); err == nil {
				classes = append(classes, c)
			}
		}
	}

	var backups []string
	backupDir := filepath.Join(s.cfg.DataDir, "backups")
	if entries, err := os.ReadDir(backupDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".db") {
				backups = append(backups, e.Name())
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(backups)))
	}

	s.render(w, r, "settings.html", map[string]interface{}{
		"Title":           "Pengaturan Instansi",
		"Classifications": classes,
		"Officials":       s.listOfficials(),
		"Backups":         backups,
	})
}

func (s *Server) handleDeleteLogo(w http.ResponseWriter, r *http.Request) {
	old := s.loadSettings().LogoFilename
	if old != "" {
		safeRemoveFile(s.cfg.BrandingDir, old)
		_, _ = s.db.Exec(`INSERT INTO settings (key, value) VALUES ('logo_filename', '') ON CONFLICT(key) DO UPDATE SET value = ''`)
	}
	setFlash(w, "success", "Logo instansi berhasil dihapus.")
	http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
}

func (s *Server) handleOfficialCreate(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	title := strings.TrimSpace(r.FormValue("title"))
	nip := strings.TrimSpace(r.FormValue("nip"))
	if name == "" || title == "" {
		setFlash(w, "error", "Nama dan jabatan perangkat desa wajib diisi.")
		http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
		return
	}
	if nip == "" {
		nip = "-"
	}
	if _, err := s.db.Exec(
		`INSERT INTO officials (name, title, nip, is_active, sort_order) VALUES (?, ?, ?, 1, (SELECT COALESCE(MAX(sort_order),0)+10 FROM officials))`,
		name, title, nip,
	); err != nil {
		setFlash(w, "error", "Gagal menambahkan perangkat desa.")
		http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
		return
	}
	setFlash(w, "success", "Perangkat desa berhasil ditambahkan.")
	http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
}

func (s *Server) handleOfficialDelete(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	_, _ = s.db.Exec(`DELETE FROM officials WHERE id = ?`, id)
	setFlash(w, "success", "Perangkat desa berhasil dihapus.")
	http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
}

func (s *Server) handleSettingsSave(w http.ResponseWriter, r *http.Request) {
	keys := []string{
		"village_name", "district", "regency", "province", "village_code",
		"address", "postal_code", "phone", "email",
		"head_name", "head_title", "head_nip", "secretary_name", "secretary_nip",
		"numbering_mode", "paper_size",
	}
	for _, k := range keys {
		val := strings.TrimSpace(r.FormValue(k))
		if _, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, val); err != nil {
			setFlash(w, "error", "Gagal menyimpan pengaturan.")
			http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
			return
		}
	}

	// Keep primary Kades/Lurah & Sekdes/Carik rows in officials synced with settings.
	headName := strings.TrimSpace(r.FormValue("head_name"))
	headTitle := strings.TrimSpace(r.FormValue("head_title"))
	headNIP := strings.TrimSpace(r.FormValue("head_nip"))
	if headTitle == "" {
		headTitle = "Kepala Desa"
	}
	if headNIP == "" {
		headNIP = "-"
	}
	if headName != "" {
		_, _ = s.db.Exec(
			`UPDATE officials SET name = ?, title = ?, nip = ? WHERE id = (SELECT id FROM officials WHERE sort_order = 10 ORDER BY id ASC LIMIT 1)`,
			headName, headTitle, headNIP,
		)
	}
	secName := strings.TrimSpace(r.FormValue("secretary_name"))
	secNIP := strings.TrimSpace(r.FormValue("secretary_nip"))
	if secNIP == "" {
		secNIP = "-"
	}
	if secName != "" {
		_, _ = s.db.Exec(
			`UPDATE officials SET name = ?, nip = ? WHERE id = (SELECT id FROM officials WHERE sort_order = 20 ORDER BY id ASC LIMIT 1)`,
			secName, secNIP,
		)
	}

	if file, header, err := r.FormFile("logo"); err == nil {
		defer file.Close()
		allowed := map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true}
		saved, err := saveUploadedFile(file, header, s.cfg.BrandingDir, allowed, 5<<20)
		if err != nil {
			setFlash(w, "error", "Pengaturan tersimpan, tetapi logo gagal: "+err.Error())
			http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
			return
		}
		old := s.loadSettings().LogoFilename
		if _, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES ('logo_filename', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, saved); err == nil {
			safeRemoveFile(s.cfg.BrandingDir, old)
		}
	}

	setFlash(w, "success", "Pengaturan instansi berhasil disimpan.")
	http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
}

func (s *Server) handleClassificationCreate(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.FormValue("code"))
	name := strings.TrimSpace(r.FormValue("name"))
	desc := strings.TrimSpace(r.FormValue("description"))
	if code == "" || name == "" {
		setFlash(w, "error", "Kode dan nama klasifikasi wajib diisi.")
		http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
		return
	}
	_, err := s.db.Exec(`INSERT INTO classifications (code, name, description) VALUES (?, ?, ?)`, code, name, desc)
	if err != nil {
		setFlash(w, "error", "Kode klasifikasi sudah ada atau tidak valid.")
		http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
		return
	}
	setFlash(w, "success", "Kode klasifikasi berhasil ditambahkan.")
	http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
}

func (s *Server) handleClassificationDelete(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	_, _ = s.db.Exec(`DELETE FROM classifications WHERE id = ?`, id)
	setFlash(w, "success", "Kode klasifikasi dihapus.")
	http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
}

func (s *Server) handleUsersPage(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(`SELECT id, username, full_name, role, is_active, created_at FROM users ORDER BY id ASC`)
	var users []model.User
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var u model.User
			var active int
			var created string
			if err := rows.Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &active, &created); err == nil {
				u.IsActive = active == 1
				users = append(users, u)
			}
		}
	}
	s.render(w, r, "users.html", map[string]interface{}{
		"Title": "Pengguna & Hak Akses",
		"Users": users,
	})
}

func (s *Server) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	username := strings.ToLower(strings.TrimSpace(r.FormValue("username")))
	fullName := strings.TrimSpace(r.FormValue("full_name"))
	role := strings.TrimSpace(r.FormValue("role"))
	password := r.FormValue("password")

	if username == "" || fullName == "" || !isValidRole(role) || len(password) < 6 {
		setFlash(w, "error", "Lengkapi semua data pengguna (kata sandi minimal 6 karakter).")
		http.Redirect(w, r, "/pengguna", http.StatusSeeOther)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		setFlash(w, "error", "Gagal membuat hash kata sandi.")
		http.Redirect(w, r, "/pengguna", http.StatusSeeOther)
		return
	}
	_, err = s.db.Exec(
		`INSERT INTO users (username, full_name, role, password_hash, is_active) VALUES (?, ?, ?, ?, 1)`,
		username, fullName, role, string(hash),
	)
	if err != nil {
		setFlash(w, "error", "Username sudah digunakan.")
		http.Redirect(w, r, "/pengguna", http.StatusSeeOther)
		return
	}
	setFlash(w, "success", "Pengguna baru berhasil ditambahkan.")
	http.Redirect(w, r, "/pengguna", http.StatusSeeOther)
}

func (s *Server) handleUserToggle(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	me := getUser(r)
	if id == me.ID {
		setFlash(w, "error", "Anda tidak dapat menonaktifkan akun sendiri.")
		http.Redirect(w, r, "/pengguna", http.StatusSeeOther)
		return
	}
	_, _ = s.db.Exec(`UPDATE users SET is_active = CASE WHEN is_active = 1 THEN 0 ELSE 1 END WHERE id = ?`, id)
	setFlash(w, "success", "Status pengguna diperbarui.")
	http.Redirect(w, r, "/pengguna", http.StatusSeeOther)
}

func (s *Server) handleUserResetPassword(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	newPass := r.FormValue("new_password")
	if len(newPass) < 6 {
		setFlash(w, "error", "Kata sandi baru minimal 6 karakter.")
		http.Redirect(w, r, "/pengguna", http.StatusSeeOther)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPass), bcrypt.DefaultCost)
	if err != nil {
		setFlash(w, "error", "Gagal memperbarui kata sandi.")
		http.Redirect(w, r, "/pengguna", http.StatusSeeOther)
		return
	}
	_, _ = s.db.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, string(hash), id)
	_, _ = s.db.Exec(`DELETE FROM sessions WHERE user_id = ?`, id)
	setFlash(w, "success", "Kata sandi pengguna berhasil direset.")
	http.Redirect(w, r, "/pengguna", http.StatusSeeOther)
}

func (s *Server) isLoginLocked(key string) bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	a, ok := s.attempts[key]
	if !ok {
		return false
	}
	if time.Now().After(a.until) {
		delete(s.attempts, key)
		return false
	}
	return a.failures >= 8
}

func (s *Server) recordLoginFailure(key string) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	now := time.Now()
	a := s.attempts[key]
	if now.After(a.until) {
		a.failures = 0
	}
	a.failures++
	a.until = now.Add(10 * time.Minute)
	s.attempts[key] = a
}

func (s *Server) clearLoginFailure(key string) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	delete(s.attempts, key)
}

func (s *Server) handleBackupDownload(w http.ResponseWriter, r *http.Request) {
	tmpFile, err := os.CreateTemp(s.cfg.DataDir, "backup-*.db")
	if err != nil {
		http.Error(w, "Gagal membuat backup", http.StatusInternalServerError)
		return
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	_ = os.Remove(tmpPath)
	defer os.Remove(tmpPath)

	escaped := strings.ReplaceAll(tmpPath, "'", "''")
	if _, err := s.db.Exec(fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		http.Error(w, "Gagal mengekspor database: "+err.Error(), http.StatusInternalServerError)
		return
	}

	downloadName := fmt.Sprintf("backup-arsip-surat-%s.db", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Disposition", `attachment; filename="`+downloadName+`"`)
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, tmpPath)
}

func (s *Server) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	file, _, err := r.FormFile("backup_file")
	if err != nil {
		setFlash(w, "error", "Pilih file backup database (.db) terlebih dahulu.")
		http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
		return
	}
	defer file.Close()

	// Verify SQLite magic header before touching active data.
	header := make([]byte, 16)
	if _, err := io.ReadFull(file, header); err != nil || !bytes.Equal(header, []byte("SQLite format 3\x00")) {
		setFlash(w, "error", "File yang diunggah bukan database SQLite yang valid.")
		http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
		return
	}

	tmpPath := filepath.Join(s.cfg.DataDir, "restore-incoming.db")
	dst, err := os.Create(tmpPath)
	if err != nil {
		setFlash(w, "error", "Gagal menyiapkan file pemulihan.")
		http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
		return
	}
	if _, err := io.Copy(dst, io.MultiReader(bytes.NewReader(header), io.LimitReader(file, 100<<20))); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmpPath)
		setFlash(w, "error", "Gagal membaca file backup.")
		http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
		return
	}
	_ = dst.Close()

	// Validate SQLite integrity before staging the restore file (SP-006).
	if checkDB, err := sql.Open("sqlite", tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		setFlash(w, "error", "File backup tidak dapat dibuka.")
		http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
		return
	} else {
		var integrity string
		err := checkDB.QueryRow(`PRAGMA quick_check`).Scan(&integrity)
		_ = checkDB.Close()
		if err != nil || !strings.EqualFold(integrity, "ok") {
			_ = os.Remove(tmpPath)
			setFlash(w, "error", "File backup rusak atau gagal uji integritas SQLite.")
			http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
			return
		}
	}

	// Take a safety snapshot before restoring.
	backupDir := filepath.Join(s.cfg.DataDir, "backups")
	_ = os.MkdirAll(backupDir, 0o750)
	safetyPath := filepath.Join(backupDir, "pre-restore-"+time.Now().Format("20060102-150405")+".db")
	escSafety := strings.ReplaceAll(safetyPath, "'", "''")
	_, _ = s.db.Exec(fmt.Sprintf("VACUUM INTO '%s'", escSafety))

	// Stage restored database so database.Open swaps it atomically on next startup.
	stagedPath := s.cfg.DBPath + ".restore"
	if err := os.Rename(tmpPath, stagedPath); err != nil {
		_ = os.Remove(tmpPath)
		setFlash(w, "error", "Gagal menyimpan file restore: "+err.Error())
		http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
		return
	}
	setFlash(w, "success", "Backup tervalidasi & backup pengaman dibuat. Tutup lalu buka kembali aplikasi untuk menerapkan database hasil restore.")
	http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
}
