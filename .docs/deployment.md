# Deployment — Arsip Surat Desa

## Target 1: Desktop Standalone (Windows 10/11, 1 PC)
```powershell
go build -ldflags="-H=windowsgui -s -w" -o exe\ArsipSuratDesa.exe ./cmd/desktop
```
- Membuka jendela aplikasi mandiri (`--start-maximized`, `--no-proxy-server`).
- Folder `data/` dan `uploads/` relatif terhadap lokasi `.exe` (portabel).

## Target 2: Server Lokal / LAN / VPS
```powershell
go build -o arsip-surat.exe ./cmd/server
```
- Env opsional: `APP_PORT` (`8090`), `DATA_DIR` (`./data`), `UPLOAD_DIR` (`./uploads`), `COOKIE_SECURE` (`true` di balik HTTPS), `DEFAULT_ADMIN_PASSWORD`.

## Backup & Rollback
- Auto-backup harian tersimpan di `data/backups/auto-backup-YYYYMMDD.db` (retensi 14 hari).
- Restore melalui menu **Pengaturan Desa → Restore dari File .db** (membuat `pre-restore-*.db` dan uji `PRAGMA quick_check` otomatis).
