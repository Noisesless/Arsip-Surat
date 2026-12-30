# Security Audit — Arsip Surat Desa

`[ANTI-STALE]` Audit komponen SP terakhir: `2026-12-30`.

| Kode | Aspek | Status | Bukti |
|---|---|---|---|
| `SP-001` | SQL Injection | **PASS** | Seluruh query CRUD memakai prepared statement `?`; identifier migrasi hardcoded; path `VACUUM INTO` berasal dari server/temp dir. |
| `SP-002` | XSS / Template HTML | **PASS** | `docengine.SanitizeHTML()` memblokir `<script>`, `<iframe>`, `<object>`, `<embed>`, `<applet>`, `<meta>`, `<link>`, `<base>`, `<form>`, `on*=`, `javascript:`/`vbscript:`/`data:text/html`; nilai warga di-escape via `html.EscapeString`; `handleHistoryPrint` melakukan sanitasi ulang (defense-in-depth). |
| `SP-003` | CSRF & Redirect | **PASS** | 31/31 route `POST` terautentikasi dilindungi CSRF (`requireRole` / `requireCSRF` termasuk `/logout`); fallback redirect memakai `safeRedirectTarget()`. |
| `SP-006` | Upload, Path Traversal & Excel | **PASS** | Allowlist ekstensi, magic-byte check, nama file acak, `isPathInside()`, `sanitizeExcelCell()` anti formula injection, `PRAGMA quick_check` sebelum restore `.db`. |
| `SP-008` | Auth & Session | **PASS** | `bcrypt`, cookie `HttpOnly` + `SameSite=Lax`, pencabutan sesi lama saat ganti/reset password, offline SVG captcha single-use (`ConstantTimeCompare`), rate-limit login `8/10m`. |
| `SP-032` | Secret Hygiene | **PASS** | 0 API key/token/private key hardcoded; `data/`, `uploads/`, `.env*`, `exe/`, `test-output/` masuk `.gitignore`. |
| `SP-033` | Security Headers | **PASS** | `X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN`, `Referrer-Policy`, `Permissions-Policy`, `Content-Security-Policy` dasar. |
