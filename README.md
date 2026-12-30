# Arsip Surat Desa

Aplikasi surat menyurat, disposisi, dan kearsipan kependudukan untuk Kantor Desa / Kalurahan. Berjalan **100% offline sebagai satu file executable native** (Go + SQLite WAL, tanpa Docker, MySQL, PHP, Node, maupun internet).

## Fitur Utama

- **Dashboard Modern:** Jam & tanggal real-time, kalender bulanan interaktif, grafik tren surat masuk/keluar 6 bulan, kartu ringkasan, dan akses cepat.
- **Surat Masuk, Disposisi & Surat Keluar:** Nomor agenda & penomoran surat otomatis, upload lampiran scan (`PDF/JPG/PNG/WEBP`), modal edit lengkap, lembar disposisi siap cetak, dan **Buku Agenda** (cetak & export Excel).
- **4 Mode Penomoran Surat:** Terpisah per layanan, per jenis surat, gabungan semua surat, atau per kode klasifikasi standar (`005`, `090`, `470`, `471`, `474`, `510`, `590`).
- **Database Warga Dinamis (35 Kolom KK):** CRUD warga lengkap, tambah/hapus kolom kustom, pencarian cepat, **import Excel (`.xlsx`) dengan merge otomatis**, dan **export Excel (`.xlsx`)** termasuk kolom kustom tambahan.
- **Dual-Engine Template Surat:** **44 template siap cetak** (`A4` & `F4 / Folio`) + upload/edit **Microsoft Word (`.docx`)**, **Lihat Template Utuh**, **Pratinjau Sebelum Cetak**, dan editor template langsung di aplikasi.
- **Penandatangan Lengkap:** Master **Perangkat Desa / Pamong** untuk pilihan tanda tangan **Kepala Desa / Lurah**, **`a.n.`**, dan **`u.b.`** tanpa mengetik ulang.
- **Mode Gelap & Terang:** Toggle switch `Terang` / `Gelap` tersimpan otomatis (halaman cetak kertas tetap putih bersih).
- **Keamanan & Offline Assets:** Login bcrypt, captcha SVG offline kontras tinggi, ikon mata kata sandi, CSRF pada semua aksi mutasi, rate-limit login, sanitasi HTML & formula Excel, validasi magic-byte upload, pencabutan sesi saat ganti/reset password, **auto-backup harian (`data/backups/`)**, serta **backup & restore `.db`** dengan uji integritas SQLite.
- **Font & Ikon Bundled:** `Plus Jakarta Sans`, `Source Sans 3`, dan `Phosphor Icons` tertanam langsung di binary (100% offline).

## Menjalankan Aplikasi

### Mode Server / Dev
```powershell
go build -o arsip-surat.exe ./cmd/server
.\arsip-surat.exe
```
Buka `http://localhost:8090` di browser.

### Mode Desktop Standalone (Windows)
```powershell
go build -ldflags="-H=windowsgui -s -w" -o exe\ArsipSuratDesa.exe ./cmd/desktop
```
Klik dua kali `exe\ArsipSuratDesa.exe` untuk membuka jendela aplikasi mandiri (maximized sesuai resolusi layar, tanpa jendela CMD hitam).

## Konfigurasi Lingkungan (Opsional)

| Variabel | Default | Keterangan |
|---|---|---|
| `APP_PORT` | `8090` | Port HTTP server |
| `DATA_DIR` | `./data` | Direktori database SQLite WAL & `backups/` |
| `UPLOAD_DIR` | `./uploads` | Direktori logo, template Word, lampiran, dan hasil cetak |
| `COOKIE_SECURE` | `false` | Ubah ke `true` saat berjalan di belakang HTTPS |
| `DEFAULT_ADMIN_PASSWORD` | *(diisi saat init)* | Kata sandi admin awal ketika database baru pertama dibuat |

## Keamanan Awal
Segera ubah kata sandi akun awal melalui menu **Profil** setelah instalasi pertama. Jangan pernah mengunggah file `.env`, `data/`, atau `uploads/` berisi data warga asli ke repository publik.
