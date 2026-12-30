# Routes Map — Arsip Surat Desa

## Public & Auth
- `GET /static/*` — Aset statis offline (CSS, JS, Phosphor Icons, Fonts)
- `GET /branding/{filename}` — File logo instansi
- `GET /login`, `GET /login/captcha`, `POST /login`
- `POST /logout` (Auth + CSRF)
- `GET /profile`, `POST /profile/password` (Auth + CSRF)
- `GET /petunjuk` (Auth)

## Dashboard & Core
- `GET /` — Bento Dashboard (Jam, Kalender, Tren 6 Bulan, KPI)
- `GET /warga`, `GET /warga/api/search`, `POST /warga/create`, `POST /warga/{id}/update`, `POST /warga/{id}/delete`
- `GET /warga/fields`, `POST /warga/fields/create`, `POST /warga/fields/{id}/delete`
- `GET /warga/import`, `POST /warga/import`, `GET /warga/export`, `GET /warga/template-excel`

## Template & Generator Surat
- `GET /templates`, `POST /templates/create`, `POST /templates/create-html`
- `GET /templates/{id}/edit`, `POST /templates/{id}/update`, `POST /templates/{id}/update-html`
- `POST /templates/{id}/toggle`, `POST /templates/{id}/delete`
- `GET /templates/{id}/download`, `GET /templates/{id}/preview`
- `GET /templates/generate`, `POST /templates/generate` (`?preview=1` untuk pratinjau tanpa simpan)
- `GET /riwayat-surat/{id}/download`, `GET /riwayat-surat/{id}/cetak`, `POST /riwayat-surat/{id}/delete`

## Persuratan & Agenda
- `GET /surat-masuk`, `POST /surat-masuk/create`, `POST /surat-masuk/{id}/update`, `POST /surat-masuk/{id}/delete`, `GET /surat-masuk/{id}/lampiran`
- `GET /disposisi`, `POST /disposisi/create`, `POST /disposisi/{id}/status`, `POST /disposisi/{id}/delete`, `GET /disposisi/{id}/cetak`
- `GET /surat-keluar`, `POST /surat-keluar/create`, `POST /surat-keluar/{id}/update`, `POST /surat-keluar/{id}/delete`, `GET /surat-keluar/{id}/lampiran`
- `GET /agenda`, `GET /agenda/export`, `GET /agenda/cetak`

## Administrasi
- `GET /pengaturan`, `POST /pengaturan`, `POST /pengaturan/hapus-logo`
- `POST /perangkat/create`, `POST /perangkat/{id}/delete`
- `POST /klasifikasi/create`, `POST /klasifikasi/{id}/delete`
- `GET /pengguna`, `POST /pengguna/create`, `POST /pengguna/{id}/toggle`, `POST /pengguna/{id}/reset-password`
- `GET /backup`, `POST /backup/restore`
