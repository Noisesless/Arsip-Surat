# Architecture — Arsip Surat Desa

Arsitektur 3-layer bersih dalam satu module Go (`arsip-surat`) dengan embed aset statis & template ke dalam single binary native.

```
Presentation (web/templates + web/static embedded via embed.go)
    │
HTTP Handler & Middleware (internal/handler)
  - Auth Session (SQLite), RBAC (admin / lurah / operator)
  - CSRF Validation, Security Headers, Login Rate Limit, Offline SVG Captcha
    │
Document Engine (internal/docengine)
  - Pure Go OpenXML .docx placeholder detector & replacer
  - HTML template sanitizer, tag resolver ([tag] & {{tag}}), print normalizer
    │
Data Access (internal/database + SQLite WAL via modernc.org/sqlite)
  - 4 PRAGMA wajib: WAL, synchronous=NORMAL, foreign_keys=ON, busy_timeout=5000
  - Auto-backup harian (data/backups/) + staged restore (PRAGMA quick_check)
```

## Entry Points
- `cmd/server/main.go` — Server HTTP standar (default `:8090`).
- `cmd/desktop/main.go` — Launcher desktop Windows (`-H=windowsgui`, port `127.0.0.1:0`, `--start-maximized`, single-instance lock, profile watchdog anti-handoff Edge).
