# Database Schema — Arsip Surat Desa

Engine: SQLite pure-Go (`modernc.org/sqlite`), mode WAL (`journal_mode=WAL`, `synchronous=NORMAL`, `foreign_keys=ON`, `busy_timeout=5000`).

| Tabel | Fungsi |
|---|---|
| `users` | Akun pengguna (`admin`, `lurah`, `operator`), password bcrypt |
| `sessions` | Sesi aktif HttpOnly + token CSRF + expiry |
| `settings` | Key-value profil desa, penomoran surat, ukuran kertas default (`A4`/`F4`), logo |
| `classifications` | Kode klasifikasi surat standar (`005`, `090`, `470`, `471`, `474`, `510`, `590`) |
| `officials` | Master perangkat desa / pamong untuk penandatangan (`Kepala Desa / Lurah`, `a.n.`, `u.b.`) |
| `citizen_fields` | Definisi kolom dinamis tambahan warga (`field_key`, `label`, `field_type`) |
| `citizens` | Data warga inti + `custom_data` (JSON untuk kolom KK lengkap & kustom) |
| `letter_templates` | Dual-engine (`html` & `docx`), `form_fields` JSON, `placeholders` JSON, `classification_code` |
| `incoming_letters` | Agenda surat masuk & lampiran |
| `dispositions` | Lembar disposisi terkait `incoming_letters` (`ON DELETE CASCADE`) |
| `outgoing_letters` | Register surat keluar & keterkaitan template/warga |
| `letter_history` | Arsip cetak `.docx` atau snapshot `rendered_html` |

Backup otomatis dibuat sekali sehari di `data/backups/auto-backup-YYYYMMDD.db` (maks 14 snapshot).
