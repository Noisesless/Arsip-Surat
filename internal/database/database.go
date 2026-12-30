package database

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"arsip-surat/internal/config"
	"arsip-surat/internal/docengine"
	"arsip-surat/internal/model"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

// Open connects to SQLite using modernc.org/sqlite with mandatory WAL pragmas.
func Open(cfg *config.Config) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o750); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	// Apply staged database restore before opening SQLite (created by POST /backup/restore).
	staged := cfg.DBPath + ".restore"
	if _, err := os.Stat(staged); err == nil {
		_ = os.Remove(cfg.DBPath + "-wal")
		_ = os.Remove(cfg.DBPath + "-shm")
		if err := os.Rename(staged, cfg.DBPath); err != nil {
			return nil, fmt.Errorf("apply restore db: %w", err)
		}
	}

	dsn := cfg.DBPath + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// Single writer pool prevents SQLITE_BUSY contention inside one native process.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply pragma %q: %w", p, err)
		}
	}

	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	if err := seed(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("seed: %w", err)
	}

	// Perform lightweight daily auto-backup into data/backups/ (keeps last 14 snapshots).
	_ = AutoBackupDaily(db, cfg)

	return db, nil
}

// AutoBackupDaily creates one SQLite backup snapshot per calendar day in data/backups/.
func AutoBackupDaily(db *sql.DB, cfg *config.Config) error {
	backupDir := filepath.Join(cfg.DataDir, "backups")
	if err := os.MkdirAll(backupDir, 0o750); err != nil {
		return err
	}
	target := filepath.Join(backupDir, "auto-backup-"+time.Now().Format("20060102")+".db")
	if _, err := os.Stat(target); err == nil {
		return nil // already backed up today
	}
	escaped := strings.ReplaceAll(target, "'", "''")
	if _, err := db.Exec(fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		return err
	}

	entries, err := os.ReadDir(backupDir)
	if err != nil {
		return nil
	}
	var backups []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "auto-backup-") && strings.HasSuffix(e.Name(), ".db") {
			backups = append(backups, e.Name())
		}
	}
	sort.Strings(backups)
	for len(backups) > 14 {
		_ = os.Remove(filepath.Join(backupDir, backups[0]))
		backups = backups[1:]
	}
	return nil
}

func migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE,
			full_name TEXT NOT NULL,
			role TEXT NOT NULL CHECK(role IN ('admin','lurah','operator')),
			password_hash TEXT NOT NULL,
			is_active INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);`,
		`CREATE TABLE IF NOT EXISTS sessions (
			token TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL,
			csrf_token TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS classifications (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			code TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS officials (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			title TEXT NOT NULL,
			nip TEXT NOT NULL DEFAULT '-',
			is_active INTEGER NOT NULL DEFAULT 1,
			sort_order INTEGER NOT NULL DEFAULT 10
		);`,
		`CREATE TABLE IF NOT EXISTS citizen_fields (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			field_key TEXT NOT NULL UNIQUE,
			label TEXT NOT NULL,
			field_type TEXT NOT NULL DEFAULT 'text' CHECK(field_type IN ('text','number','date','select','textarea')),
			options TEXT NOT NULL DEFAULT '',
			required INTEGER NOT NULL DEFAULT 0,
			is_system INTEGER NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 100
		);`,
		`CREATE TABLE IF NOT EXISTS citizens (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			nik TEXT NOT NULL UNIQUE,
			no_kk TEXT NOT NULL DEFAULT '',
			full_name TEXT NOT NULL,
			gender TEXT NOT NULL DEFAULT '',
			birth_place TEXT NOT NULL DEFAULT '',
			birth_date TEXT NOT NULL DEFAULT '',
			religion TEXT NOT NULL DEFAULT '',
			marital_status TEXT NOT NULL DEFAULT '',
			education TEXT NOT NULL DEFAULT '',
			occupation TEXT NOT NULL DEFAULT '',
			blood_type TEXT NOT NULL DEFAULT '',
			citizenship TEXT NOT NULL DEFAULT 'WNI',
			address TEXT NOT NULL DEFAULT '',
			rt TEXT NOT NULL DEFAULT '',
			rw TEXT NOT NULL DEFAULT '',
			hamlet TEXT NOT NULL DEFAULT '',
			father_name TEXT NOT NULL DEFAULT '',
			mother_name TEXT NOT NULL DEFAULT '',
			residence_status TEXT NOT NULL DEFAULT 'Aktif',
			custom_data TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);`,
		`CREATE INDEX IF NOT EXISTS idx_citizens_name ON citizens(full_name);`,
		`CREATE INDEX IF NOT EXISTS idx_citizens_hamlet ON citizens(hamlet);`,
		`CREATE TABLE IF NOT EXISTS letter_templates (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			code TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			category TEXT NOT NULL DEFAULT 'Surat Keterangan',
			classification_code TEXT NOT NULL DEFAULT '470',
			number_format TEXT NOT NULL DEFAULT '{{kode}}/{{urut}}/{{bulan_romawi}}/{{tahun}}',
			description TEXT NOT NULL DEFAULT '',
			engine TEXT NOT NULL DEFAULT 'docx',
			filename TEXT NOT NULL DEFAULT '',
			html_content TEXT NOT NULL DEFAULT '',
			form_fields TEXT NOT NULL DEFAULT '[]',
			header_mode INTEGER NOT NULL DEFAULT 1,
			placeholders TEXT NOT NULL DEFAULT '[]',
			is_active INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);`,
		`CREATE TABLE IF NOT EXISTS incoming_letters (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			agenda_number TEXT NOT NULL UNIQUE,
			letter_number TEXT NOT NULL,
			letter_date TEXT NOT NULL,
			received_date TEXT NOT NULL,
			sender TEXT NOT NULL,
			subject TEXT NOT NULL,
			urgency TEXT NOT NULL DEFAULT 'Biasa',
			status TEXT NOT NULL DEFAULT 'Baru',
			classification TEXT NOT NULL DEFAULT '',
			notes TEXT NOT NULL DEFAULT '',
			attachment TEXT NOT NULL DEFAULT '',
			created_by INTEGER,
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_incoming_received ON incoming_letters(received_date);`,
		`CREATE TABLE IF NOT EXISTS dispositions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			incoming_letter_id INTEGER NOT NULL,
			from_user TEXT NOT NULL,
			to_recipient TEXT NOT NULL,
			instruction TEXT NOT NULL,
			deadline TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'Menunggu',
			notes TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			FOREIGN KEY (incoming_letter_id) REFERENCES incoming_letters(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS outgoing_letters (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			letter_number TEXT NOT NULL UNIQUE,
			letter_date TEXT NOT NULL,
			recipient TEXT NOT NULL,
			subject TEXT NOT NULL,
			classification TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'Diterbitkan',
			notes TEXT NOT NULL DEFAULT '',
			attachment TEXT NOT NULL DEFAULT '',
			template_id INTEGER,
			citizen_id INTEGER,
			created_by INTEGER,
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			FOREIGN KEY (template_id) REFERENCES letter_templates(id) ON DELETE SET NULL,
			FOREIGN KEY (citizen_id) REFERENCES citizens(id) ON DELETE SET NULL,
			FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_outgoing_date ON outgoing_letters(letter_date);`,
		`CREATE TABLE IF NOT EXISTS letter_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			template_id INTEGER,
			template_name TEXT NOT NULL,
			citizen_id INTEGER,
			citizen_name TEXT NOT NULL,
			citizen_nik TEXT NOT NULL DEFAULT '',
			letter_number TEXT NOT NULL,
			output_type TEXT NOT NULL DEFAULT 'docx',
			filename TEXT NOT NULL DEFAULT '',
			rendered_html TEXT NOT NULL DEFAULT '',
			created_by INTEGER,
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			FOREIGN KEY (template_id) REFERENCES letter_templates(id) ON DELETE SET NULL,
			FOREIGN KEY (citizen_id) REFERENCES citizens(id) ON DELETE SET NULL,
			FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL
		);`,
	}

	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}

	// Idempotent column upgrades for existing databases created before Dual-Engine.
	alterCols := []struct {
		table string
		col   string
		def   string
	}{
		{"letter_templates", "engine", "TEXT NOT NULL DEFAULT 'docx'"},
		{"letter_templates", "html_content", "TEXT NOT NULL DEFAULT ''"},
		{"letter_templates", "form_fields", "TEXT NOT NULL DEFAULT '[]'"},
		{"letter_templates", "header_mode", "INTEGER NOT NULL DEFAULT 1"},
		{"letter_history", "output_type", "TEXT NOT NULL DEFAULT 'docx'"},
		{"letter_history", "rendered_html", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, a := range alterCols {
		if !columnExists(db, a.table, a.col) {
			if _, err := db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", a.table, a.col, a.def)); err != nil {
				return err
			}
		}
	}
	return nil
}

func columnExists(db *sql.DB, table, col string) bool {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err == nil {
			if strings.EqualFold(name, col) {
				return true
			}
		}
	}
	return false
}

type openSIDSeedItem struct {
	Code          string                    `json:"code"`
	Slug          string                    `json:"slug"`
	Name          string                    `json:"name"`
	Category      string                    `json:"category"`
	NumberFormat  string                    `json:"number_format"`
	Header        int                       `json:"header"`
	ValidityValue int                       `json:"validity_value"`
	ValidityUnit  string                    `json:"validity_unit"`
	HTMLContent   string                    `json:"html_content"`
	FormFields    []model.TemplateFormField `json:"form_fields"`
}

// SeedOpenSIDTemplates imports the embedded OpenSID HTML templates once if no HTML templates exist yet.
func SeedOpenSIDTemplates(db *sql.DB, rawJSON []byte) error {
	if len(rawJSON) == 0 {
		return nil
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM letter_templates WHERE engine = 'html'`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	var items []openSIDSeedItem
	if err := json.Unmarshal(rawJSON, &items); err != nil {
		return fmt.Errorf("parse opensid seed: %w", err)
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	usedCodes := map[string]int{}
	for _, it := range items {
		if strings.TrimSpace(it.Name) == "" || strings.TrimSpace(it.HTMLContent) == "" {
			continue
		}
		baseCode := strings.ToUpper(strings.TrimSpace(it.Code))
		if baseCode == "" {
			baseCode = "OS"
		}
		code := "OS-" + baseCode
		if n, exists := usedCodes[code]; exists {
			usedCodes[code] = n + 1
			code = fmt.Sprintf("%s-%d", code, n+1)
		} else {
			usedCodes[code] = 1
		}

		numFmt := strings.TrimSpace(it.NumberFormat)
		if numFmt == "" {
			numFmt = "{{kode}}/{{urut}}/{{bulan_romawi}}/{{tahun}}"
		}
		ffBytes, _ := json.Marshal(it.FormFields)
		ph := docengine.ExtractHTMLPlaceholders(it.HTMLContent)
		phBytes, _ := json.Marshal(ph)
		headerMode := 1
		if it.Header == 0 {
			headerMode = 0
		}

		classCode := mapOpenSIDClassification(code)
		_, err := tx.Exec(
			`INSERT OR IGNORE INTO letter_templates
			 (code, name, category, classification_code, number_format, description, engine, filename, html_content, form_fields, header_mode, placeholders, is_active)
			 VALUES (?, ?, ?, ?, ?, ?, 'html', '', ?, ?, ?, ?, 1)`,
			code,
			strings.TrimSpace(it.Name),
			strings.TrimSpace(it.Category),
			classCode,
			numFmt,
			"Template standar siap cetak (dapat diubah atau dihapus).",
			it.HTMLContent,
			string(ffBytes),
			headerMode,
			string(phBytes),
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func mapOpenSIDClassification(templateCode string) string {
	switch templateCode {
	case "OS-S-46":
		return "090"
	case "OS-S-02", "OS-S-03", "OS-S-04", "OS-S-08", "OS-S-10", "OS-S-36", "OS-S-38", "OS-S-41", "OS-S-41-2", "OS-S-43", "OS-471.1":
		return "470"
	case "OS-S-17", "OS-S-18", "OS-S-19", "OS-S-20", "OS-S-21", "OS-S-22", "OS-S-23", "OS-S-30", "OS-S-32", "OS-S-33", "OS-S-34", "OS-S-35", "OS-S-39", "OS-S-50":
		return "471"
	case "OS-500", "OS-S-05", "OS-S-16", "OS-S-48":
		return "510"
	case "OS-S-40", "OS-S-49", "OS-845":
		return "590"
	default:
		return "474"
	}
}

func seed(db *sql.DB) error {
	// Default admin user (only if no users exist).
	var userCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		return err
	}
	if userCount == 0 {
		adminPass := os.Getenv("DEFAULT_ADMIN_PASSWORD")
		if adminPass == "" {
			adminPass = "admin123"
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(adminPass), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := db.Exec(
			`INSERT INTO users (username, full_name, role, password_hash, is_active) VALUES (?, ?, ?, ?, 1)`,
			"admin", "Administrator / Sekdes", "admin", string(hash),
		); err != nil {
			return err
		}
	}

	// Default village settings.
	defaultSettings := map[string]string{
		"village_name":   "Desa Sukamaju",
		"district":       "Kecamatan Contoh",
		"regency":        "Kabupaten Contoh",
		"province":       "Provinsi",
		"village_code":   "33.01.01.2001",
		"address":        "Jl. Raya Balai Desa No. 1",
		"postal_code":    "53200",
		"phone":          "-",
		"email":          "desa@contoh.desa.id",
		"head_name":      "Nama Kepala Desa",
		"head_title":     "Kepala Desa",
		"head_nip":       "-",
		"secretary_name": "Nama Sekretaris Desa",
		"secretary_nip":  "-",
		"logo_filename":  "",
		"numbering_mode": "per_service_all",
		"paper_size":     "A4",
	}
	for k, v := range defaultSettings {
		if _, err := db.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES (?, ?)`, k, v); err != nil {
			return err
		}
	}

	// Common village letter classifications.
	classes := [][3]string{
		{"470", "Kependudukan", "Surat keterangan domisili, pindah, biodata, dan identitas warga"},
		{"471", "Catatan Sipil", "Keterangan kelahiran, kematian, perkawinan, dan perceraian"},
		{"474", "Keterangan Umum", "SKTM, pengantar SKCK, izin keramaian, dan keterangan umum"},
		{"510", "Perekonomian & Usaha", "Surat keterangan usaha dan perizinan mikro"},
		{"590", "Pertanahan", "Keterangan riwayat tanah, batas tanah, dan kepemilikan"},
		{"005", "Undangan", "Surat undangan rapat dan kegiatan desa"},
		{"090", "Tugas & Perjalanan", "Surat tugas dan perjalanan dinas perangkat desa"},
	}
	for _, c := range classes {
		if _, err := db.Exec(`INSERT OR IGNORE INTO classifications (code, name, description) VALUES (?, ?, ?)`, c[0], c[1], c[2]); err != nil {
			return err
		}
	}

	// Ensure custom fields matching the 35-column KK format (data_kk_lengkap.xlsx) exist.
	kkFields := []struct {
		key   string
		label string
		ftype string
		order int
	}{
		{"no_hp", "No. HP / WhatsApp", "text", 10},
		{"nama_kepala_keluarga", "Nama Kepala Keluarga", "text", 20},
		{"alamat_desa", "Alamat (Desa)", "text", 30},
		{"kode_pos", "Kode Pos", "text", 40},
		{"kecamatan", "Kecamatan", "text", 50},
		{"kabupaten_kota", "Kabupaten/Kota", "text", 60},
		{"provinsi", "Provinsi", "text", 70},
		{"dikeluarkan_tanggal", "Dikeluarkan Tanggal", "date", 80},
		{"no_urut_kk", "No Urut", "number", 90},
		{"tanggal_perkawinan", "Tanggal Perkawinan (YYYY-MM-DD)", "date", 100},
		{"hubungan_keluarga", "Status Hubungan Dalam Keluarga", "text", 110},
		{"no_paspor", "No. Paspor", "text", 120},
		{"no_kitap", "No. KITAP", "text", 130},
		{"nik_ayah", "NIK Ayah", "text", 140},
		{"tgl_lahir_ayah", "Tanggal Lahir Ayah (YYYY-MM-DD)", "date", 150},
		{"nik_ibu", "NIK Ibu", "text", 160},
		{"tgl_lahir_ibu", "Tanggal Lahir Ibu (YYYY-MM-DD)", "date", 170},
		{"nama_berkas_pdf", "Nama Berkas PDF", "text", 180},
	}
	for _, f := range kkFields {
		if _, err := db.Exec(
			`INSERT OR IGNORE INTO citizen_fields (field_key, label, field_type, options, required, is_system, sort_order) VALUES (?, ?, ?, '', 0, 0, ?)`,
			f.key, f.label, f.ftype, f.order,
		); err != nil {
			return err
		}
	}

	// Seed starter officials if empty (synced from village head & secretary settings).
	var offCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM officials`).Scan(&offCount); err == nil && offCount == 0 {
		var headName, headTitle, headNIP, secName, secNIP string
		_ = db.QueryRow(`SELECT value FROM settings WHERE key='head_name'`).Scan(&headName)
		_ = db.QueryRow(`SELECT value FROM settings WHERE key='head_title'`).Scan(&headTitle)
		_ = db.QueryRow(`SELECT value FROM settings WHERE key='head_nip'`).Scan(&headNIP)
		_ = db.QueryRow(`SELECT value FROM settings WHERE key='secretary_name'`).Scan(&secName)
		_ = db.QueryRow(`SELECT value FROM settings WHERE key='secretary_nip'`).Scan(&secNIP)
		if headTitle == "" {
			headTitle = "Kepala Desa"
		}
		if headNIP == "" {
			headNIP = "-"
		}
		if secNIP == "" {
			secNIP = "-"
		}
		if headName != "" {
			_, _ = db.Exec(`INSERT INTO officials (name, title, nip, is_active, sort_order) VALUES (?, ?, ?, 1, 10)`, headName, headTitle, headNIP)
		}
		if secName != "" {
			_, _ = db.Exec(`INSERT INTO officials (name, title, nip, is_active, sort_order) VALUES (?, 'Sekretaris Desa', ?, 1, 20)`, secName, secNIP)
		}
	}

	return nil
}
