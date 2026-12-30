package handler

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/json"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"arsip-surat/internal/config"
	"arsip-surat/internal/model"
)

type loginAttempt struct {
	failures int
	until    time.Time
}

type captchaEntry struct {
	code      string
	expiresAt time.Time
}

type ctxKey string

const (
	ctxUserKey    ctxKey = "user"
	ctxSessionKey ctxKey = "session"
)

// Server holds shared application dependencies.
type Server struct {
	db        *sql.DB
	cfg       *config.Config
	templates map[string]*template.Template
	staticFS  http.Handler
	loginMu   sync.Mutex
	attempts  map[string]loginAttempt
	captchaMu sync.Mutex
	captchas  map[string]captchaEntry
}

// NewServer parses embedded templates and prepares the HTTP server handler.
func NewServer(db *sql.DB, cfg *config.Config, templateFS, staticFS embed.FS) (*Server, error) {
	funcMap := template.FuncMap{
		"eq": func(a, b interface{}) bool { return a == b },
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b },
		"fmtDate": formatIndonesianDate,
		"join":    strings.Join,
		"withPrefix": func(prefix, val string) string {
			v := strings.TrimSpace(val)
			if v == "" {
				return ""
			}
			lv := strings.ToLower(v)
			lp := strings.ToLower(strings.TrimSpace(prefix))
			if strings.HasPrefix(lv, lp+" ") || strings.HasPrefix(lv, "kota ") || strings.HasPrefix(lv, "kapanewon ") || strings.HasPrefix(lv, "kalurahan ") {
				return v
			}
			return prefix + " " + v
		},
		"notDash": func(val string) bool {
			v := strings.TrimSpace(val)
			return v != "" && v != "-"
		},
		"hasRole": func(u *model.User, roles ...string) bool {
			if u == nil {
				return false
			}
			for _, r := range roles {
				if u.Role == r {
					return true
				}
			}
			return false
		},
		"customVal": func(m map[string]string, k string) string {
			if m == nil {
				return ""
			}
			return m[k]
		},
		"citizenJSON": func(c model.Citizen) string {
			payload := map[string]interface{}{
				"id":               c.ID,
				"nik":              c.NIK,
				"no_kk":            c.NoKK,
				"full_name":        c.FullName,
				"gender":           c.Gender,
				"birth_place":      c.BirthPlace,
				"birth_date":       c.BirthDate,
				"religion":         c.Religion,
				"marital_status":   c.MaritalStatus,
				"education":        c.Education,
				"occupation":       c.Occupation,
				"blood_type":       c.BloodType,
				"citizenship":      c.Citizenship,
				"address":          c.Address,
				"rt":               c.RT,
				"rw":               c.RW,
				"hamlet":           c.Hamlet,
				"father_name":      c.FatherName,
				"mother_name":      c.MotherName,
				"residence_status": c.ResidenceStatus,
				"custom":           c.CustomData,
			}
			b, err := json.Marshal(payload)
			if err != nil {
				return "{}"
			}
			return string(b)
		},
		"toJSON": func(v interface{}) string {
			b, err := json.Marshal(v)
			if err != nil {
				return "{}"
			}
			return string(b)
		},
		"dict": func(values ...interface{}) map[string]interface{} {
			d := make(map[string]interface{}, len(values)/2)
			for i := 0; i+1 < len(values); i += 2 {
				if k, ok := values[i].(string); ok {
					d[k] = values[i+1]
				}
			}
			return d
		},
	}

	pages, err := fs.Glob(templateFS, "web/templates/pages/*.html")
	if err != nil {
		return nil, err
	}

	parsed := make(map[string]*template.Template, len(pages))
	for _, page := range pages {
		name := filepath.Base(page)
		if name == "login.html" || name == "disposition_print.html" || name == "agenda_print.html" || name == "letter_print.html" {
			t, err := template.New(name).Funcs(funcMap).ParseFS(templateFS, page)
			if err != nil {
				return nil, err
			}
			parsed[name] = t
			continue
		}
		t, err := template.New("layout.html").Funcs(funcMap).ParseFS(templateFS, "web/templates/layout.html", page)
		if err != nil {
			return nil, err
		}
		parsed[name] = t
	}

	subStatic, err := fs.Sub(staticFS, "web/static")
	if err != nil {
		return nil, err
	}

	return &Server{
		db:        db,
		cfg:       cfg,
		templates: parsed,
		staticFS:  http.StripPrefix("/static/", http.FileServer(http.FS(subStatic))),
		attempts:  make(map[string]loginAttempt),
		captchas:  make(map[string]captchaEntry),
	}, nil
}

// Routes registers all HTTP endpoints.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// Static & branding assets
	mux.Handle("GET /static/", s.staticFS)
	mux.HandleFunc("GET /branding/{filename}", s.handleBrandingFile)

	// Auth
	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("GET /login/captcha", s.handleLoginCaptcha)
	mux.HandleFunc("POST /login", s.handleLoginSubmit)
	mux.HandleFunc("POST /logout", s.requireAuth(s.requireCSRF(s.handleLogout)))
	mux.HandleFunc("GET /profile", s.requireAuth(s.handleProfilePage))
	mux.HandleFunc("POST /profile/password", s.requireAuth(s.requireCSRF(s.handleChangePassword)))

	// Dashboard
	mux.HandleFunc("GET /{$}", s.requireAuth(s.handleDashboard))

	// Dynamic Citizen Database & Excel
	mux.HandleFunc("GET /warga", s.requireAuth(s.handleCitizensList))
	mux.HandleFunc("GET /warga/api/search", s.requireAuth(s.handleCitizensSearchAPI))
	mux.HandleFunc("POST /warga/create", s.requireRole(s.handleCitizenSave, "admin", "operator"))
	mux.HandleFunc("POST /warga/{id}/update", s.requireRole(s.handleCitizenSave, "admin", "operator"))
	mux.HandleFunc("POST /warga/{id}/delete", s.requireRole(s.handleCitizenDelete, "admin", "operator"))
	mux.HandleFunc("GET /warga/fields", s.requireRole(s.handleCitizenFieldsPage, "admin", "lurah", "operator"))
	mux.HandleFunc("POST /warga/fields/create", s.requireRole(s.handleCitizenFieldCreate, "admin"))
	mux.HandleFunc("POST /warga/fields/{id}/delete", s.requireRole(s.handleCitizenFieldDelete, "admin"))
	mux.HandleFunc("GET /warga/import", s.requireRole(s.handleCitizensImportPage, "admin", "operator"))
	mux.HandleFunc("POST /warga/import", s.requireRole(s.handleCitizensImportSubmit, "admin", "operator"))
	mux.HandleFunc("GET /warga/export", s.requireAuth(s.handleCitizensExport))
	mux.HandleFunc("GET /warga/template-excel", s.requireAuth(s.handleCitizensExcelTemplate))

	// Word & HTML (OpenSID) Templates & Letter Generator
	mux.HandleFunc("GET /templates", s.requireAuth(s.handleTemplatesList))
	mux.HandleFunc("POST /templates/create", s.requireRole(s.handleTemplateCreate, "admin", "operator"))
	mux.HandleFunc("POST /templates/create-html", s.requireRole(s.handleTemplateCreateHTML, "admin", "operator"))
	mux.HandleFunc("GET /templates/{id}/edit", s.requireRole(s.handleTemplateEditPage, "admin", "operator"))
	mux.HandleFunc("POST /templates/{id}/update", s.requireRole(s.handleTemplateUpdate, "admin", "operator"))
	mux.HandleFunc("POST /templates/{id}/update-html", s.requireRole(s.handleTemplateUpdateHTML, "admin", "operator"))
	mux.HandleFunc("POST /templates/{id}/toggle", s.requireRole(s.handleTemplateToggle, "admin", "operator"))
	mux.HandleFunc("POST /templates/{id}/delete", s.requireRole(s.handleTemplateDelete, "admin"))
	mux.HandleFunc("GET /templates/{id}/download", s.requireAuth(s.handleTemplateDownload))
	mux.HandleFunc("GET /templates/{id}/preview", s.requireAuth(s.handleTemplatePreview))
	mux.HandleFunc("GET /templates/generate", s.requireAuth(s.handleGeneratePage))
	mux.HandleFunc("POST /templates/generate", s.requireRole(s.handleGenerateSubmit, "admin", "operator", "lurah"))
	mux.HandleFunc("GET /riwayat-surat/{id}/download", s.requireAuth(s.handleHistoryDownload))
	mux.HandleFunc("GET /riwayat-surat/{id}/cetak", s.requireAuth(s.handleHistoryPrint))
	mux.HandleFunc("POST /riwayat-surat/{id}/delete", s.requireRole(s.handleHistoryDelete, "admin"))

	// Incoming Mail, Dispositions, Outgoing Mail, Agenda
	mux.HandleFunc("GET /surat-masuk", s.requireAuth(s.handleIncomingList))
	mux.HandleFunc("POST /surat-masuk/create", s.requireRole(s.handleIncomingSave, "admin", "operator"))
	mux.HandleFunc("POST /surat-masuk/{id}/update", s.requireRole(s.handleIncomingSave, "admin", "operator", "lurah"))
	mux.HandleFunc("POST /surat-masuk/{id}/delete", s.requireRole(s.handleIncomingDelete, "admin"))
	mux.HandleFunc("GET /surat-masuk/{id}/lampiran", s.requireAuth(s.handleIncomingAttachment))

	mux.HandleFunc("GET /disposisi", s.requireAuth(s.handleDispositionsList))
	mux.HandleFunc("POST /disposisi/create", s.requireRole(s.handleDispositionCreate, "admin", "lurah"))
	mux.HandleFunc("POST /disposisi/{id}/status", s.requireRole(s.handleDispositionStatus, "admin", "lurah", "operator"))
	mux.HandleFunc("POST /disposisi/{id}/delete", s.requireRole(s.handleDispositionDelete, "admin"))
	mux.HandleFunc("GET /disposisi/{id}/cetak", s.requireAuth(s.handleDispositionPrint))

	mux.HandleFunc("GET /surat-keluar", s.requireAuth(s.handleOutgoingList))
	mux.HandleFunc("POST /surat-keluar/create", s.requireRole(s.handleOutgoingSave, "admin", "operator"))
	mux.HandleFunc("POST /surat-keluar/{id}/update", s.requireRole(s.handleOutgoingSave, "admin", "operator", "lurah"))
	mux.HandleFunc("POST /surat-keluar/{id}/delete", s.requireRole(s.handleOutgoingDelete, "admin"))
	mux.HandleFunc("GET /surat-keluar/{id}/lampiran", s.requireAuth(s.handleOutgoingAttachment))

	mux.HandleFunc("GET /agenda", s.requireAuth(s.handleAgendaPage))
	mux.HandleFunc("GET /agenda/export", s.requireAuth(s.handleAgendaExport))
	mux.HandleFunc("GET /agenda/cetak", s.requireAuth(s.handleAgendaPrint))

	// Settings, Classifications, Users, Backup
	mux.HandleFunc("GET /pengaturan", s.requireRole(s.handleSettingsPage, "admin", "lurah"))
	mux.HandleFunc("POST /pengaturan", s.requireRole(s.handleSettingsSave, "admin"))
	mux.HandleFunc("POST /pengaturan/hapus-logo", s.requireRole(s.handleDeleteLogo, "admin"))
	mux.HandleFunc("POST /perangkat/create", s.requireRole(s.handleOfficialCreate, "admin"))
	mux.HandleFunc("POST /perangkat/{id}/delete", s.requireRole(s.handleOfficialDelete, "admin"))
	mux.HandleFunc("POST /klasifikasi/create", s.requireRole(s.handleClassificationCreate, "admin"))
	mux.HandleFunc("POST /klasifikasi/{id}/delete", s.requireRole(s.handleClassificationDelete, "admin"))
	mux.HandleFunc("GET /pengguna", s.requireRole(s.handleUsersPage, "admin"))
	mux.HandleFunc("POST /pengguna/create", s.requireRole(s.handleUserCreate, "admin"))
	mux.HandleFunc("POST /pengguna/{id}/toggle", s.requireRole(s.handleUserToggle, "admin"))
	mux.HandleFunc("POST /pengguna/{id}/reset-password", s.requireRole(s.handleUserResetPassword, "admin"))
	mux.HandleFunc("GET /backup", s.requireRole(s.handleBackupDownload, "admin"))
	mux.HandleFunc("POST /backup/restore", s.requireRole(s.handleBackupRestore, "admin"))
	mux.HandleFunc("GET /petunjuk", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		s.render(w, r, "guide.html", map[string]interface{}{
			"Title": "Petunjuk Penggunaan",
		})
	}))

	return s.withSecurityHeaders(mux)
}

func (s *Server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w)
		next.ServeHTTP(w, r)
	})
}

func (s *Server) currentAuth(r *http.Request) (*model.User, *model.Session, bool) {
	c, err := r.Cookie(s.cfg.SessionCookie)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return nil, nil, false
	}

	var sess model.Session
	var u model.User
	var expStr string
	var isActive int
	err = s.db.QueryRow(
		`SELECT s.token, s.user_id, s.csrf_token, s.expires_at,
		        u.id, u.username, u.full_name, u.role, u.is_active
		   FROM sessions s
		   JOIN users u ON u.id = s.user_id
		  WHERE s.token = ?`,
		c.Value,
	).Scan(&sess.Token, &sess.UserID, &sess.CSRFToken, &expStr, &u.ID, &u.Username, &u.FullName, &u.Role, &isActive)
	if err != nil || isActive != 1 {
		return nil, nil, false
	}

	exp, err := time.Parse(time.RFC3339, expStr)
	if err != nil || time.Now().After(exp) {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE token = ?`, c.Value)
		return nil, nil, false
	}
	sess.ExpiresAt = exp
	u.IsActive = true
	return &u, &sess, true
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, sess, ok := s.currentAuth(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		ctx := context.WithValue(r.Context(), ctxUserKey, u)
		ctx = context.WithValue(ctx, ctxSessionKey, sess)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) requireRole(next http.HandlerFunc, roles ...string) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		u := getUser(r)
		allowed := false
		for _, role := range roles {
			if u.Role == role {
				allowed = true
				break
			}
		}
		if !allowed {
			setFlash(w, "error", "Anda tidak memiliki hak akses untuk tindakan tersebut.")
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if r.Method == http.MethodPost {
			if !s.verifyCSRF(r) {
				setFlash(w, "error", "Sesi formulir tidak valid. Silakan ulangi.")
				http.Redirect(w, r, safeRedirectTarget(r, "/"), http.StatusSeeOther)
				return
			}
		}
		next(w, r)
	})
}

func (s *Server) requireCSRF(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && !s.verifyCSRF(r) {
			setFlash(w, "error", "Sesi formulir tidak valid. Silakan ulangi.")
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func (s *Server) verifyCSRF(r *http.Request) bool {
	sess := getSession(r)
	if sess == nil || sess.CSRFToken == "" {
		return false
	}
	// Parse multipart form only when needed, preserving form values.
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		_ = r.ParseMultipartForm((s.cfg.MaxUploadMB + 2) << 20)
	} else {
		_ = r.ParseForm()
	}
	token := r.FormValue("csrf_token")
	if token == "" {
		token = r.Header.Get("X-CSRF-Token")
	}
	if len(token) != len(sess.CSRFToken) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(sess.CSRFToken)) == 1
}

func getUser(r *http.Request) *model.User {
	if u, ok := r.Context().Value(ctxUserKey).(*model.User); ok {
		return u
	}
	return nil
}

func getSession(r *http.Request) *model.Session {
	if s, ok := r.Context().Value(ctxSessionKey).(*model.Session); ok {
		return s
	}
	return nil
}

func (s *Server) loadSettings() model.Settings {
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return model.Settings{VillageName: "Desa / Kalurahan", HeadTitle: "Kepala Desa"}
	}
	defer rows.Close()
	m := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err == nil {
			m[k] = v
		}
	}
	numMode := m["numbering_mode"]
	if numMode == "" {
		numMode = "per_service_all"
	}
	paper := m["paper_size"]
	if paper != "A4" && paper != "F4" {
		paper = "A4"
	}
	return model.Settings{
		VillageName:      m["village_name"],
		District:         m["district"],
		Regency:          m["regency"],
		Province:         m["province"],
		VillageCode:      m["village_code"],
		Address:          m["address"],
		PostalCode:       m["postal_code"],
		Phone:            m["phone"],
		Email:            m["email"],
		HeadName:         m["head_name"],
		HeadTitle:        m["head_title"],
		HeadNIP:          m["head_nip"],
		SecretaryName:    m["secretary_name"],
		SecretaryNIP:     m["secretary_nip"],
		LogoFilename:     m["logo_filename"],
		NumberingMode:    numMode,
		DefaultPaperSize: paper,
	}
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, page string, data map[string]interface{}) {
	t, ok := s.templates[page]
	if !ok {
		http.Error(w, "Template not found: "+page, http.StatusInternalServerError)
		return
	}
	if data == nil {
		data = make(map[string]interface{})
	}
	data["User"] = getUser(r)
	if sess := getSession(r); sess != nil {
		data["CSRFToken"] = sess.CSRFToken
	}
	data["Settings"] = s.loadSettings()
	data["CurrentPath"] = r.URL.Path
	fk, fm := readFlash(w, r)
	data["FlashKind"] = fk
	data["FlashMsg"] = fm

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.Execute(w, data); err != nil {
		log.Printf("template render error (%s): %v", page, err)
	}
}
