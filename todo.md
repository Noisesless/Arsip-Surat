# TODO — ARSIP SURAT DESA (8 FASE)

## Fase 1 — Fondasi Proyek & Database SQLite WAL
- [ ] Inisialisasi `go.mod` (`arsip-surat`) & instal dependensi terverifikasi (`modernc.org/sqlite`, `github.com/xuri/excelize/v2`, `golang.org/x/crypto`)
- [ ] Buat `.gitignore`, `internal/config/`, `internal/database/` (4 PRAGMA WAL, migrasi skema idempotent, seed admin & pengaturan default & contoh klasifikasi)
- [ ] Buat `internal/docengine/docx.go` (pure Go OpenXML placeholder detector & replacer yang aman untuk split XML runs)

## Fase 2 — Keamanan, Auth, RBAC & Pengaturan Instansi
- [ ] Implementasi session store SQLite, middleware auth, RBAC (`admin`, `lurah`, `operator`), CSRF token, security headers, upload sanitizer
- [ ] Handler login, logout, ganti password, manajemen pengguna (khusus `admin`)
- [ ] Handler pengaturan desa/kalurahan, upload logo, dan backup SQLite

## Fase 3 — Database Warga Dinamis & Import/Export Excel
- [ ] CRUD `citizen_fields` (tambah/kurang kolom dinamis warga)
- [ ] CRUD data warga dengan pencarian, pagination, dan dukungan field kustom
- [ ] Import Excel (`.xlsx`) otomatis & download template Excel + export Excel (`.xlsx`) termasuk kolom dinamis

## Fase 4 — Manajemen Template Surat Word & Generator Cetak
- [ ] CRUD template surat `.docx` (upload, edit, aktif/nonaktif, hapus, preview daftar variabel terdeteksi)
- [ ] Form generate surat dari template + autocomplete/pilih warga + input variabel manual + penomoran otomatis
- [ ] Endpoint unduh `.docx` terisi + pencatatan otomatis ke riwayat cetak & surat keluar

## Fase 5 — Surat Masuk, Disposisi & Surat Keluar
- [ ] CRUD Surat Masuk + nomor agenda otomatis + upload lampiran scan
- [ ] CRUD & cetak Lembar Disposisi terkait surat masuk
- [ ] CRUD Surat Keluar + format nomor otomatis berbasis klasifikasi + upload lampiran

## Fase 6 — Buku Agenda, Laporan & Export
- [ ] Halaman Buku Agenda & filter (tanggal, klasifikasi, status)
- [ ] Export Excel (`.xlsx`) Buku Agenda Surat Masuk & Keluar
- [ ] Tampilan cetak HTML bersih (`@media print`) untuk agenda & disposisi

## Fase 7 — UI Templates, Design System CSS & Responsivitas
- [ ] Bangun `web/static/css/app.css` (`@layer`, `oklch()`, token `--vibe-*` Cloud Dancer, 8pt grid, responsif 1366px + Android 360/393/412px)
- [ ] Bangun `web/static/js/app.js` (vanilla JS ringan: sidebar toggle, citizen picker, modal native `<dialog>`, copy placeholder)
- [ ] Bangun seluruh template Go `html/template` (layout, login, dashboard, warga, fields, templates, generate, surat masuk, disposisi, surat keluar, agenda, settings, users)

## Fase 8 — Build Native, Verifikasi & Dokumentasi
- [ ] Uji `go vet ./...`, `go build -o arsip-surat.exe ./cmd/server`, dan jalankan server lokal + uji fungsional smoke test
- [ ] Uji generator `.docx` end-to-end dengan sample template & data warga
- [ ] Verifikasi keamanan (CSRF, auth guard, path traversal, upload validation, secret scan)
- [ ] Update `app-context.md`, `handover.md`, dan ringkasan `README.md` cara pakai native di Windows/Linux
