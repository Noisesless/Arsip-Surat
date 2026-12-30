package config

import (
	"os"
	"path/filepath"
	"strings"
)

// Config holds runtime paths and server settings.
type Config struct {
	Addr          string
	DataDir       string
	DBPath        string
	UploadDir     string
	TemplateDir   string
	IncomingDir   string
	OutgoingDir   string
	GeneratedDir  string
	BrandingDir   string
	SessionCookie string
	SecureCookie  bool
	MaxUploadMB   int64
}

// Load builds configuration from environment variables with safe local defaults.
func Load() (*Config, error) {
	addr := strings.TrimSpace(os.Getenv("APP_ADDR"))
	if addr == "" {
		port := strings.TrimSpace(os.Getenv("APP_PORT"))
		if port == "" {
			port = "8090"
		}
		addr = ":" + port
	}

	dataDir := strings.TrimSpace(os.Getenv("DATA_DIR"))
	if dataDir == "" {
		dataDir = filepath.Join(".", "data")
	}
	uploadDir := strings.TrimSpace(os.Getenv("UPLOAD_DIR"))
	if uploadDir == "" {
		uploadDir = filepath.Join(".", "uploads")
	}

	dbPath := strings.TrimSpace(os.Getenv("DB_PATH"))
	if dbPath == "" {
		dbPath = filepath.Join(dataDir, "arsip-surat.db")
	}

	secureCookie := strings.EqualFold(strings.TrimSpace(os.Getenv("COOKIE_SECURE")), "true")

	cfg := &Config{
		Addr:          addr,
		DataDir:       dataDir,
		DBPath:        dbPath,
		UploadDir:     uploadDir,
		TemplateDir:   filepath.Join(uploadDir, "templates"),
		IncomingDir:   filepath.Join(uploadDir, "surat-masuk"),
		OutgoingDir:   filepath.Join(uploadDir, "surat-keluar"),
		GeneratedDir:  filepath.Join(uploadDir, "generated"),
		BrandingDir:   filepath.Join(uploadDir, "branding"),
		SessionCookie: "arsip_session",
		SecureCookie:  secureCookie,
		MaxUploadMB:   15,
	}

	dirs := []string{
		cfg.DataDir,
		cfg.UploadDir,
		cfg.TemplateDir,
		cfg.IncomingDir,
		cfg.OutgoingDir,
		cfg.GeneratedDir,
		cfg.BrandingDir,
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}
