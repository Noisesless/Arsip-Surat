# Tech Stack — Arsip Surat Desa

- **Language / Runtime:** Go `1.26.5` (pure Go, zero CGO)
- **HTTP Router & Templating:** `net/http` `ServeMux` + `html/template` + `embed.FS`
- **Database:** SQLite WAL via `modernc.org/sqlite v1.64.0`
- **Excel Engine:** `github.com/xuri/excelize/v2 v2.11.1`
- **Crypto / Auth:** `golang.org/x/crypto v0.62.0` (`bcrypt`)
- **Word Engine:** Inline pure Go OpenXML zip replacer (`internal/docengine/docx.go`)
- **HTML Letter Engine:** Inline pure Go sanitizer, tag resolver & print normalizer (`internal/docengine/html.go`)
- **Frontend Assets (Offline):** Bundled `Plus Jakarta Sans`, `Source Sans 3`, `Phosphor Icons`, vanilla CSS & JS
