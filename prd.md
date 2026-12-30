<!-- CORE IDENTITY LOCK — IMMUTABLE AFTER PRD APPROVAL -->

## 🔒 CORE IDENTITY LOCK (IMMUTABLE AFTER PRD APPROVAL)

| Parameter Identitas | Nilai Terkunci | Status |
| :--- | :--- | :--- |
| **Nama Aplikasi** | `Arsip Surat Desa` | 🔒 IMMUTABLE |
| **Tipe Aplikasi** | `Web App (Administrasi Kantor Desa / Kalurahan)` | 🔒 IMMUTABLE |
| **Skala & Scope** | `Kantor Desa / Kalurahan (Internal Instansi, 3-20 pengguna)` | 🔒 IMMUTABLE |
| **Core Value** | `Mengintegrasikan arsip surat masuk, surat keluar, disposisi, database warga dinamis (import/export Excel), dan cetak surat otomatis dari template Word (.docx).` | 🔒 IMMUTABLE |
| **Mode Proyek** | `Pembangunan Baru dari Nol` | 🔒 IMMUTABLE |
| **Tech Stack** | `Go 1.26.5 + net/http + html/template + modernc.org/sqlite (WAL) + Vanilla CSS` | 🔒 IMMUTABLE |
| **Package Manager** | `go mod` | 🔒 IMMUTABLE |
| **Palet No.** | `5` | 🔒 IMMUTABLE |
| **Nama Kluster Palet** | `Cloud Dancer` | 🔒 IMMUTABLE |
| **Hex: Bg / Surface** | `#F1F5F9 / #FFFFFF` | 🔒 IMMUTABLE |
| **Hex: Accent1 / Accent2** | `#008080 / #94A3B8` | 🔒 IMMUTABLE |
| **Hex: Text Utama** | `#0F172A` | 🔒 IMMUTABLE |
| **Mode Tema** | `Static Light` | 🔒 IMMUTABLE |
| **Font Family** | `Plus Jakarta Sans (Heading) + Source Sans 3 (Body)` | 🔒 IMMUTABLE |
| **Icon Library** | `Phosphor Icons` | 🔒 IMMUTABLE |
| **Geometri Box** | `Rounded 6–10px (var(--radius-md))` | 🔒 IMMUTABLE |
| **Avatar Shape** | `Lingkaran Sempurna (rounded-full)` | 🔒 IMMUTABLE |
| **Navigasi Model** | `Vertical Sidebar Kiri` | 🔒 IMMUTABLE |
| **Hero Layout** | `Widget Grid Dashboard` | 🔒 IMMUTABLE |
| **Captcha** | `No Captcha — Native Validation Only` | 🔒 IMMUTABLE |
| **Fase Aktif** | `Fase 1 dari 8` | 🔄 DYNAMIC |
| **Terakhir Diperbarui** | `2026-12-30` | 🔄 DYNAMIC |

---

# PRODUCT REQUIREMENTS DOCUMENT — ARSIP SURAT DESA

## 1. PROJECT IDENTITY & CORE PURPOSE
- **Nama Project:** Arsip Surat Desa
- **Tipe Aplikasi:** Web App Administrasi Surat Menyurat & Kependudukan Internal Kantor Desa / Kalurahan
- **Skala & Scope:** Internal Kantor Desa / Kalurahan (3–20 perangkat desa)
- **Target Pengguna:**
  1. `admin` (Admin / Sekdes / Carik): Akses penuh seluruh modul, manajemen user, pengaturan desa, manajemen field dinamis warga, manajemen template surat, dan backup database.
  2. `lurah` (Lurah / Kepala Desa): Dashboard monitoring, disposisi surat masuk, melihat/memverifikasi surat keluar & arsip, cetak laporan.
  3. `operator` (Staf Pelayanan / Operator): Input & kelola surat masuk/keluar, kelola data warga, import Excel, generate & cetak surat dari template Word.
- **Core Value:** Satu aplikasi native ringan (single binary, zero setup database) untuk mengelola surat masuk, surat keluar, disposisi, database warga yang fleksibel (kolom dapat ditambah/dikurangi), template surat Word (`.docx` dapat ditambah/dikurangi), serta cetak surat otomatis dari data warga.
- **MVP Goal:** Perangkat desa dapat menjalankan satu file executable native, login, mengimpor data warga dari Excel, menambah/mengurangi kolom data warga, mengunggah/mengelola template `.docx`, mencetak surat yang terisi otomatis dari database, serta mencatat surat masuk, surat keluar, dan disposisi beserta lampiran.

## 2. TECH STACK & ARCHITECTURE
- **Runtime:** Go 1.26.5 (`windows/amd64` native, pure Go tanpa CGO).
- **HTTP Server & Routing:** Standard library `net/http` `ServeMux` (default dev port: `8090`).
- **Database:** SQLite via `modernc.org/sqlite` (pure Go, zero CGO) dengan 4 PRAGMA wajib:
  - `PRAGMA journal_mode = WAL;`
  - `PRAGMA synchronous = NORMAL;`
  - `PRAGMA foreign_keys = ON;`
  - `PRAGMA busy_timeout = 5000;`
- **Template & Frontend:** Go `html/template` (embedded via `embed.FS`), CSS modern (`@layer`, `oklch()`, `var(--vibe-*)`, 8pt grid, responsif 1366px + mobile 360/393/412px), vanilla JS ringan, Phosphor Icons.
- **Document Engine:**
  - `.docx` mail-merge: Inline pure Go OpenXML zip replacer (`internal/docengine/docx.go`) yang menangani placeholder `{{variabel}}` termasuk yang terpecah lintas XML `<w:r>/<w:t>` runs, plus auto-detector placeholder.
  - `.xlsx` import/export: `github.com/xuri/excelize/v2`.
- **Auth & Security:** `golang.org/x/crypto/bcrypt`, HttpOnly SameSite=Lax cookie session di SQLite, CSRF double-submit / synchronizer token pada form mutasi, prepared statements di semua query, upload validation (ekstensi + MIME + ukuran + sanitasi path), security headers.
- **Struktur Layer (3-Layer Clean Architecture):**
  - `cmd/server/main.go` — Entry point, konfigurasi, graceful shutdown, embed static/templates.
  - `internal/config/` — Env & path resolver (`./data/`, `./uploads/`).
  - `internal/database/` — Koneksi SQLite WAL, schema migration idempotent, seed awal.
  - `internal/repository/` — Akses data SQL (prepared statements).
  - `internal/service/` — Business logic (auth, warga dinamis, excel, surat, template, penomoran).
  - `internal/docengine/` — Parser & generator `.docx` OpenXML pure Go.
  - `internal/handler/` — HTTP handlers, middleware (auth, role, CSRF, logging, headers).
  - `web/templates/` & `web/static/` — UI templates dan stylesheet/JS (di-embed ke binary).

## 3. FITUR UTAMA
1. **Dashboard Ringkasan:** Statistik surat masuk, surat keluar, disposisi aktif, jumlah warga, jumlah template, dan aktivitas terbaru.
2. **Database Warga Dinamis:**
   - CRUD data warga lengkap (NIK, No. KK, Nama, JK, Tempat/Tgl Lahir, Agama, Status Kawin, Pendidikan, Pekerjaan, Gol. Darah, Kewarganegaraan, Alamat, RT, RW, Dusun/Padukuhan, Nama Ayah, Nama Ibu, Status Penduduk).
   - **Skema Dinamis (Tambah/Kurang Kolom):** Admin dapat menambah atau menghapus field kustom warga (disimpan di tabel `citizen_fields` dan nilai di JSON `custom_data`).
   - **Import Excel (`.xlsx`)** dengan preview & pemetaan kolom otomatis (mendukung kolom standar maupun kolom kustom).
   - **Export Excel (`.xlsx`)** dan download file template Excel impor.
3. **Manajemen Template Surat Word (`.docx`):**
   - CRUD penuh (tambah/upload `.docx`, ubah metadata/kode klasifikasi/format nomor, aktif/nonaktif, hapus).
   - Auto-detect semua placeholder `{{variabel}}` dari isi dokumen Word (body, header, footer, table).
   - Panduan daftar variabel warga & instansi yang siap disalin ke Word.
4. **Generate & Cetak Surat Otomatis:**
   - Pilih template surat → cari & pilih warga (NIK/Nama) → isi input tambahan jika ada variabel manual (misal: keperluan, tujuan, keterangan) → generate nomor surat otomatis → unduh file `.docx` siap cetak + simpan riwayat surat keluar & arsip cetak.
5. **Surat Masuk & Disposisi:**
   - CRUD surat masuk (no. agenda otomatis, no. surat asal, tgl surat, tgl terima, pengirim, perihal, sifat, status, upload lampiran PDF/JPG/PNG).
   - Lembar Disposisi berjenjang (dari Lurah/Sekdes ke staf/kasi, instruksi, batas waktu, status tindak lanjut) + tampilan cetak lembar disposisi.
6. **Surat Keluar & Penomoran Otomatis:**
   - CRUD surat keluar dengan format nomor otomatis berbasis klasifikasi surat (`{{kode}}/{{urut}}/{{bulan_romawi}}/{{tahun}}`), upload lampiran arsip, dan keterkaitan ke riwayat cetak template warga.
7. **Buku Agenda & Laporan:**
   - Filter berdasarkan rentang tanggal, klasifikasi, status.
   - Export Buku Agenda Surat Masuk & Keluar ke Excel (`.xlsx`).
   - Tampilan cetak HTML bersih (`@media print`).
8. **Pengaturan Instansi & Pengguna:**
   - Profil Desa/Kalurahan (nama desa, kecamatan, kabupaten, provinsi, kode wilayah, alamat, telepon, email, nama & NIP/NIK Kades/Lurah & Sekdes/Carik, upload logo).
   - CRUD akun pengguna & role (`admin`, `lurah`, `operator`).
   - Download backup database SQLite (khusus `admin`).

## 4. DESAIN VISUAL (CLOUD DANCER — STATIC LIGHT)
- `--vibe-background`: `#F1F5F9` (`oklch(96.8% 0.007 247.9)`)
- `--vibe-surface`: `#FFFFFF` (`oklch(100% 0 0)`)
- `--vibe-text-main`: `#0F172A` (`oklch(20.8% 0.042 265.7)`)
- `--vibe-text-sub`: `#475569` (`oklch(44.6% 0.043 257.3)`)
- `--vibe-accent-1`: `#008080` (`oklch(53.4% 0.095 194.7)`)
- `--vibe-accent-2`: `#94A3B8` (`oklch(71.1% 0.035 256.8)`)
- `--vibe-font-head`: `'Plus Jakarta Sans', system-ui, sans-serif`
- `--vibe-font-main`: `'Source Sans 3', system-ui, sans-serif`
- Kontur: rounded `6–10px`, tanpa resting box-shadow (menggunakan tonal contrast & soft border), vertikal sidebar kiri, responsif desktop `1366×768` dan mobile `360/393/412px`.
