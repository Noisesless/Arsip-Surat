# API Spec — Arsip Surat Desa

Aplikasi dominan Server-Side Rendered (`html/template` + form `POST` ber-CSRF). Endpoint JSON / biner:

| Method | Path | Auth | Deskripsi |
|---|---|---|---|
| `GET` | `/login/captcha` | Public | Mengembalikan SVG captcha 5 karakter + cookie `HttpOnly` |
| `GET` | `/warga/api/search?q=` | Auth | JSON autocomplete warga (`id`, `nik`, `name`, `address`) maks 20 item |
| `GET` | `/warga/export` | Auth | Download `.xlsx` seluruh data warga (35 kolom KK + kolom kustom) |
| `GET` | `/warga/template-excel` | Auth | Download `.xlsx` template impor |
| `GET` | `/agenda/export?jenis=&dari=&sampai=` | Auth | Download `.xlsx` buku agenda surat masuk/keluar |
| `GET` | `/templates/{id}/download` | Auth | Download file template `.docx` |
| `GET` | `/riwayat-surat/{id}/download` | Auth | Download file hasil surat `.docx` |
| `GET` | `/surat-masuk/{id}/lampiran` | Auth | Unduh/lihat lampiran surat masuk |
| `GET` | `/surat-keluar/{id}/lampiran` | Auth | Unduh/lihat lampiran surat keluar |
| `GET` | `/backup` | Admin | Download snapshot database SQLite (`.db`) |
| `POST` | `/backup/restore` | Admin | Validasi & stage file `.db` untuk dipulihkan saat restart |
