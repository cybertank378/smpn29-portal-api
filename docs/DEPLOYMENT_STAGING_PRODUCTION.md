# Panduan Deployment Staging & Production (`smpn29-portal-api`)

Dokumen ini menjadi panduan operasional standar untuk mem-build, menguji, mendeploy, memantau, dan melakukan rollback **`smpn29-portal-api`** (5 microservice Go) di lingkungan **Staging** dan **Production** menggunakan **Dokploy + Traefik**.

---

## 1. Perbandingan Lingkungan Staging vs Production

| Komponen | Staging | Production |
|---|---|---|
| Domain API | `https://api-staging.smpn29jkt.sch.id` | `https://api.smpn29jkt.sch.id` |
| Jaringan Internal Dokploy | `dokploy-network` (`http://smpn29-portal-api:8080`) | `dokploy-network` (`http://smpn29-portal-api:8080`) |
| `APP_ENV` | `staging` | `production` (wajib `JWT_SECRET >= 32` karakter) |
| Database | PostgreSQL terpisah + PgBouncer (`transaction`) | PostgreSQL + PgBouncer (`transaction`, TLS jika lintas host) |
| Storage | Bucket R2 staging terpisah | Bucket R2 privat produksi + bucket backup |
| Moodle | Instance sandbox / test token | `https://lms.smpn29jkt.sch.id` |
| Log Nginx | File dummy / salinan log uji > 500 MB (`:ro`) | `${NGINX_LOG_HOST_PATH}` (`:ro`) + `logrotate` harian |

---

## 2. Daftar Environment Variables Wajib (Diatur di Dokploy, Jangan Commit `.env`)

- **Umum:** `APP_ENV`, `ALLOWED_ORIGINS` (`https://www.smpn29jkt.sch.id,https://smpn29jkt.sch.id`)
- **Database & Redis:** `DATABASE_URL` (mengarah ke PgBouncer port `6432`), `REDIS_URL`
- **Auth & Keamanan:** `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `OIDC_REDIRECT_URL`, `JWT_SECRET` (**min 32 karakter acak**), `FRONTEND_DASHBOARD_URL`
- **Moodle 5.3 (2-Arah):** `MOODLE_API_URL`, `MOODLE_API_TOKEN`, `MOODLE_SYNC_TOKEN` (**min 32 karakter acak**)
- **Cloudflare R2:** `R2_ENDPOINT`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET`, `R2_REGION=auto`
- **Monitoring:** `NGINX_LOG_HOST_PATH`, `MOODLE_UPSTREAM_LOG_PATH=/var/log/nginx/moodle_upstream.log`, `MOODLE_WORKER_MAP` (cek IP dengan `docker inspect`)

> [!IMPORTANT]
> Autentikasi menggunakan **`Authorization: Bearer <JWT>`** saja (tanpa cookie `smpn29_session`). Pastikan `smpn29-portal-web` mengirimkan header tersebut pada seluruh endpoint privat `/api/v1/*`.

---

## 3. Langkah Deployment Staging

1. **Verifikasi Lokal / CI:**
   ```bash
   go vet ./...
   go test -race -count=1 ./...
   govulncheck ./...
   ```
2. **Jalankan Migrasi Database & Seeder (37 tabel + 14 role):**
   ```bash
   migrate -path ./migrations -database "$DATABASE_URL" up
   psql "$DATABASE_URL" -f ./migrations/seed_roles.sql
   ```
3. **Deploy Stack via `docker-compose.api.yml` di Dokploy:**
   - Pastikan external network `dokploy-network` sudah ada.
   - Hanya `smpn29-portal-api` (`gateway`, port `8080`) yang diekspos ke Traefik.
   - Keempat service lain (`smpn29-auth-svc:8081`, `smpn29-academic-svc:8082`, `smpn29-ops-svc:8083`, `smpn29-portal-worker:8084`) **tidak** boleh diekspos ke internet.
4. **Smoke Test Wajib di Staging:**
   - `GET /health` → HTTP `200`, semua downstream (`auth`, `academic`, `ops`, `worker`) berstatus `up`.
   - `GET /openapi.json` → valid OpenAPI 3.0.3 (74+ path `/api/v1/*`).
   - `GET /metrics` → format Prometheus `http_requests_total`.
   - Uji akses privat tanpa Bearer token → HTTP `401`.
   - Uji akses `GET /api/v1/counseling/logs` oleh `ADMIN` tanpa izin BK → HTTP `403`.
   - Uji upload file spoofing (ekstensi `.pdf` isi teks) ke `POST /api/v1/files/upload` → HTTP `400`.
5. **Uji Beban & Memori (dari Mesin Terpisah):**
   ```bash
   k6 run -e BASE_URL=https://api-staging.smpn29jkt.sch.id scripts/loadtest/k6_smoke.js
   ```
   Target: `p(95) < 500ms`, `http_req_failed < 1%`. Uji juga `GET /api/v1/monitor` dengan file `moodle_upstream.log` berukuran > 500 MB.

---

## 4. Langkah Deployment Production

1. **Backup Database Sebelum Migrasi:**
   ```bash
   pg_dump "$DATABASE_URL_DIRECT" | gzip > backup_$(date +%Y%m%d_%H%M%S).sql.gz
   sha256sum backup_*.sql.gz > backup.sha256
   ```
   Simpan backup & checksum ke volume/storage backup terpisah (`./db-backups` dari container `smpn29-db-backup`).
2. **Jalankan Migrasi Baru** (jika ada perubahan skema `migrations/`):
   ```bash
   migrate -path ./migrations -database "$DATABASE_URL_DIRECT" up
   ```
3. **Konfigurasi `logrotate` Harian pada Host untuk `moodle_upstream.log`** agar volume `:ro` tidak memenuhi disk.
4. **Deploy via Dokploy** menggunakan [docker-compose.api.yml](../docker-compose.api.yml) (`Dockerfile` multi-stage `golang:1.26-alpine` → `alpine:3.20`, non-root user).
5. **Aktifkan Monitoring & Alerting:**
   - Scrape Prometheus ke `/metrics` pada `smpn29-portal-api` dan `smpn29-portal-worker`.
   - Pantau DLQ secara berkala via `GET /api/v1/admin/dlq`.
   - Pasang WAF / Cloudflare Turnstile di depan `/api/v1/auth/login` dan `POST /api/v1/public/feedback`.

---

## 5. Integrasi Penyimpanan Lokal & Backup di Dokploy

Secara default, `smpn29-ops-svc` menggunakan penyimpanan file privat lokal (`localfs`) sehingga tidak memerlukan kredensial Cloudflare R2 untuk operasional harian (e-Rapor, surat masuk/keluar, proposal, dan brankas SPJ).

### 5.1 Pengaturan Environment Variables di Dokploy
Pada tab **Environment** di project Compose `smpn29-portal-api`, pastikan variabel berikut terisi:
```env
STORAGE_DRIVER=local
LOCAL_STORAGE_DIR=/var/lib/smpn29/storage
BACKUP_DIR=/var/backups/smpn29
BACKUP_RETENTION_DAYS=14
# Opsional: sinkronisasi off-site ke server cadangan via Tailscale
BACKUP_RSYNC_TARGET=
```
*(Variabel `R2_*` dapat dikosongkan selama `STORAGE_DRIVER=local`.)*

### 5.2 Verifikasi Mount / Volume `smpn29_ops_private_storage`
1. Setelah deploy pertama, buka tab **Mounts** / **Volumes** pada service `smpn29-ops-svc` di Dokploy.
2. Pastikan named volume **`smpn29_ops_private_storage`** terpasang ke mount path **`/var/lib/smpn29/storage`**.
3. Karena nama volume sudah dikunci secara eksplisit di `docker-compose.api.yml`, volume ini tidak akan berubah nama maupun terhapus saat redeploy/rebuild container.
4. Verifikasi dari host VPS:
   ```bash
   docker volume inspect smpn29_ops_private_storage
   ```

### 5.3 Penjadwalan Backup Otomatis (Setiap Jam 02:00 WIB)
Anda dapat memilih salah satu (atau kombinasi) opsi berikut:

- **Opsi A — Dokploy Schedules / Crontab Host VPS (Dokumen + PostgreSQL terintegrasi):**
  Pastikan skrip executable (`chmod +x scripts/backup/backup.sh scripts/backup/restore.sh`), lalu jadwalkan cron:
  ```cron
  # 02:00 WIB = 19:00 UTC (sesuaikan zona waktu server)
  0 19 * * * STORAGE_VOLUME=smpn29_ops_private_storage DATABASE_URL="postgres://..." BACKUP_DIR=/var/backups/smpn29 BACKUP_RETENTION_DAYS=14 /opt/smpn29-portal-api/scripts/backup/backup.sh >> /var/log/smpn29-backup.log 2>&1
  ```
  *(Jika host tidak memakai `DATABASE_URL` langsung, ganti dengan `PG_CONTAINER=smpn29-postgres PG_USER=smpn29_admin PG_DB=smpn29_portal`.)*
  Jika `BACKUP_RSYNC_TARGET` diisi (mis. `backup@100.x.x.x:/srv/backups/smpn29/`), setiap arsip `.tar.gz`, `.sql.gz`, dan `.sha256` akan otomatis disinkronkan ke server cadangan.

- **Opsi B — Volume Backups Bawaan Dokploy:**
  Buka tab **Volume Backups** di Dokploy → pilih volume **`smpn29_ops_private_storage`** → atur tujuan (S3/MinIO/Backblaze/server eksternal) dan jadwal cron `0 19 * * *` (02:00 WIB).

### 5.4 Prosedur Uji Coba Restore Berkala
Lakukan simulasi restore minimal sebulan sekali di environment staging / volume uji agar dipastikan arsip tidak korup:
```bash
# 1. Verifikasi checksum terlebih dahulu
cd /var/backups/smpn29 && sha256sum -c backup-YYYYMMDD-HHMMSS.sha256

# 2. Uji restore ke volume uji (TIDAK menimpa volume produksi)
./scripts/backup/restore.sh \
  --storage /var/backups/smpn29/storage-YYYYMMDD-HHMMSS.tar.gz \
  --volume smpn29_ops_private_storage_test

# 3. Uji restore database ke database staging/uji
DATABASE_URL="postgres://user:pass@staging-host:5432/smpn29_portal_restore_test?sslmode=disable" \
  ./scripts/backup/restore.sh \
  --db /var/backups/smpn29/db-YYYYMMDD-HHMMSS.sql.gz

# 4. Bersihkan volume uji setelah selesai diverifikasi
docker volume rm smpn29_ops_private_storage_test
```
*(Untuk restore produksi penuh, hentikan sementara penulisan di `smpn29-ops-svc`, jalankan `restore.sh`, ketik `RESTORE` saat diminta konfirmasi, lalu restart `smpn29-ops-svc` dan verifikasi `GET /health` serta unduhan sample dokumen via `GET /api/v1/files/{id}`.)*

---

## 6. Prosedur Rollback

- **Rollback Aplikasi:** Di Dokploy, kembalikan deployment ke image tag/commit sebelumnya dan pastikan `GET /health` kembali `200`.
- **Rollback Database (hanya jika migrasi bermasalah):**
  ```bash
  migrate -path ./migrations -database "$DATABASE_URL_DIRECT" down 1
  ```
  Untuk perubahan destruktif, pulihkan dari backup `.sql.gz` yang sudah diverifikasi `sha256sum`.

---

## 7. Evaluasi Kesiapan & Sisa Technical Debt

### Sudah Siap (Zero Debt)
- Seluruh 5 binary microservice ter-compile bersih (`go vet`, `go test`, Whitebox & Blackbox AAA tests).
- 37 tabel PostgreSQL + pasangan `.down.sql` rollback 1:1 + seeder 14 role idempoten.
- 14/14 role resmi lengkap beserta guard RBAC ketat (isolasi BK, `parent_student_links`, `scopeClassId`).
- Hardening OWASP & ISO 27001 (`helmet`, `BodyLimit: 12 MiB`, sanitasi `Content-Disposition`, magic-byte sniffing, anti-spam, CSV formula-injection safe, 0 `_ =` non-`Close()`, `Dockerfile` `golang:1.26-alpine` non-root).
- CI/CD `.github/workflows/ci.yml` (`go vet`, `go test -race`, `govulncheck`, build 5 binary) & skrip `scripts/loadtest/k6_smoke.js`.

### Sisa Technical Debt yang Harus Ditutup Saat/Setelah Staging
1. **Provider Integrasi Eksternal (`dispatcher_worker.go`):** Hubungkan `NOTIFY_BROADCAST` (WA/Email), `SYNC_MOODLE_COHORT` (`core_cohort_add_cohort_members`), dan `GENERATE_RAPOR_PDF` (generator PDF + upload R2) ke kredensial vendor asli.
2. **Rate Limiter Multi-Replica:** Jika `gateway` di-scale > 1 replika, pindahkan `memoryLimiter` di `pkg/gateway/gateway.go` ke Redis (`AllowRateLimit`).
3. **Uji Non-Fungsional di Staging:** Eksekusi `k6_smoke.js` (1.000+ VUs) dan uji `reverse_reader.go` pada file log > 500 MB.
4. **Pembersihan Legacy Bertahap:** Pindahkan referensi internal dari `pkg/{config,database,redis}` lalu hapus folder monolit awal (`cmd/api`, `cmd/worker`, `internal/`).
5. **Sinkronisasi Frontend (`smpn29-web`):** Ubah `apiRequest.ts` & `useAuthSession.ts` agar memakai header `Authorization: Bearer <accessToken>` lalu jalankan ulang `npm run gen:api`.
