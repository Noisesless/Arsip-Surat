# Dependency Graph — Arsip Surat Desa

## Critical Files
- `embed.go` — Mengemas `web/templates`, `web/static`, dan `web/seed/opensid-templates.json`
- `internal/database/database.go` — Koneksi SQLite WAL, migrasi idempotent, seed 44 template & 18 kolom KK, auto-backup
- `internal/handler/server.go` — Route registry, middleware auth/RBAC/CSRF/headers, template FuncMap
- `internal/docengine/html.go` — Sanitasi XSS, tag resolver `[tag]`/`{{tag}}`, normalizer tanda tangan & tanggal

## High-Impact Files
- `internal/handler/auth_settings.go` — Login, captcha SVG, rate-limit, pengaturan, perangkat, backup/restore
- `internal/handler/templates_gen.go` — Dual-engine generator, 4 mode penomoran, pratinjau, riwayat
- `internal/handler/citizens.go` — Warga 35 kolom, kolom dinamis, merge Excel import/export
- `internal/handler/mail_dashboard.go` — Dashboard tren 6 bulan, surat masuk, disposisi, surat keluar, agenda
- `web/static/css/app.css` & `web/static/js/app.js` — Tema terang/gelap, modal, autocomplete, kalender

## Leaf Files
- `internal/config/config.go`, `internal/model/models.go`, `internal/docengine/docx.go`, `web/templates/pages/*.html`
