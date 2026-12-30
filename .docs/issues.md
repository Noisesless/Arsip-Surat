# Issues Tracker — Arsip Surat Desa

## OPEN
- Tidak ada issue terbuka.

## RESOLVED (FIFO maks 10)
1. **Desktop `.exe` langsung menutup saat Edge aktif di background** — Diperbaiki dengan deteksi handoff & pemantauan proses `window-profile` di `cmd/desktop/main.go`.
2. **Dropdown `select-manual`/`number`/`time` pada 44 template tampil sebagai text input** — Diperbaiki di `web/templates/pages/generate.html`.
3. **Import ulang Excel menimpa kolom kustom lama** — Diperbaiki dengan merge `custom_data` di `internal/handler/citizens.go`.
4. **Data warga bertanda petik memutus modal Edit** — Diperbaiki dengan helper `citizenJSON` (`encoding/json`).
5. **Tanda `:` vertikal di tengah & alamat duplikat pada cetak surat** — Diperbaiki via `vertical-align: top !important` dan deduplikasi `alamat_lengkap`.
6. **Gap tanda tangan 2/3/4 penandatangan tidak seragam & tanggal 2 baris** — Diperbaiki via `normalizePrintLayout()` & `.sig-date`.
7. **Tag `[nik_ibu]` / `[nik_ayah]` / nested `[terbilang ...]` tampil mentah** — Diperbaiki di `RenderHTMLTemplateFilled()`.
8. **Kode klasifikasi 44 template belum cocok dengan tabel master** — Disinkronkan ke 7 kode standar (`005`, `090`, `470`, `471`, `474`, `510`, `590`).
9. **Ganti ukuran kertas `A4`/`F4` saat pratinjau me-reload ke `/templates/generate`** — Diperbaiki dengan pergantian CSS `@page` client-side tanpa reload.
10. **Duplikasi label `"Lurah"` tanpa `"Kepala Desa"`** — Diseragamkan menjadi `Kepala Desa / Lurah`.
