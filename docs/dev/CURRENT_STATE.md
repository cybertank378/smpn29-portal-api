# CURRENT_STATE.md (`smpn29-portal-api`)

Status terkini selaras dengan [DATABASE.md](../DATABASE.md), [ERD.md](../ERD.md), dan [DIAGRAMS.md](../DIAGRAMS.md):

- **Database & Diagram:** 7 migrasi PostgreSQL (`000001`–`000007`, **37 tabel**, **61 relasi FK**) + seeder 14 role resmi (`migrations/seed_roles.sql`), terdokumentasi di `docs/ERD.md` dan `docs/DIAGRAMS.md`.
- **Autentikasi Bearer-Only JWT:** Seluruh endpoint privat mewajibkan `Authorization: Bearer <JWT>` (`HS256`, revokasi `jti` di Redis); cookie `smpn29_session` sudah tidak digunakan. `GET /api/v1/auth/callback` mengembalikan `{ accessToken, tokenType: "Bearer", expiresIn, user }`.
- **5 Microservice Final (seluruh 14 role = Lengkap):**
  - `cmd/gateway` (`smpn29-portal-api`, `:8080`) — streaming reverse proxy (`httputil.ReverseProxy`, `FlushInterval: -1`), `helmet`, `RequestID`, `BodyLimit: 12 MiB`, `CORS` (`AllowCredentials: true`), rate limiting terdistribusi Redis (+ *fallback* in-memory & eviksi), parallel `/health`, `/metrics` (`prometheus/client_golang`), dan `/openapi.json` (74 path `/api/v1/*`).
  - `cmd/auth-service` (`services/auth`, `:8081`) — `/api/v1/auth/*`, `/api/v1/admin/*` (+ `audit_logs`), dan endpoint akses user/kelas untuk Moodle LMS/CBT (`/api/v1/auth/moodle/users`, `/:identifier` via `Bearer <MOODLE_SYNC_TOKEN>`).
  - `cmd/academic-service` (`services/academic`, `:8082`) — `executive` (+ Supervisi/PKKS), `curriculum` (+ jadwal CRUD anti-bentrok, bulk import `exam_grades`, `sync-moodle`), `student-affairs` (+ prestasi, PPDB/MPLS, rujukan BK, approval izin), `counseling` (isolasi RBAC ketat tanpa bypass `*`), `teacher` (+ perangkat ajar & jurnal CRUD), `homeroom` (scoped `scopeClassId`), `student`, `parent` (`parent_student_links`), `reports` (presensi bulanan/semester & nilai ujian `PTS`/`UTS`/`PAS`/`PAT`/`UAS` JSON/CSV), dan `moodle-bridge` (Redis SWR 5–15m).
  - `cmd/ops-service` (`services/ops`, `:8083`) — `public` (Redis cache, verifikasi QR surat, anti-spam feedback), `cms` (CRUD + auto cache invalidation), `administration` (SIS/GTK/letters + bulk import/export CSV), `facilities` (+ aset CRUD, approval booking, `lab-logs`, guard RBAC `facilities.manage`/`assets.manage`/`bookings.manage`), `library` (guard RBAC `library.manage`, buku CRUD, sirkulasi pinjaman + denda, bulk import/export CSV), dan Cloudflare R2 (`upload` magic-byte sniff, `stream` privat `no-store`, `delete`).
  - `cmd/worker-service` (`services/worker`, `:8084`) — `POST /api/v1/attendance/scan`, `AttendanceWorker` (`pgx.Batch` + DLQ), `DispatcherWorker` pool (retry eksponensial + DLQ + pluggable `JobHandlers`), `GET /api/v1/monitor` (reverse stream reader `64 KiB` + dynamic `MOODLE_WORKER_MAP`), `GET /api/v1/admin/dlq`, `POST /api/v1/admin/dlq/retry`, `/health`, dan `/metrics`.
- **Shared Packages (`pkg/`):** `config`, `database`, `redis` (`+ cache.go` & `AllowRateLimit`), `response`, `middleware`, `metrics`, `csvutil` (anti formula injection), dan `gateway`. Monolit legacy (`cmd/api`, `cmd/worker`, `internal/`) telah dihapus.
- **Keamanan, CI/CD & Container:**
  - `Dockerfile` multi-stage (`golang:1.26-alpine` → `alpine:3.20`, non-root user) & `docker-compose.api.yml` siap Dokploy.
  - `.github/workflows/ci.yml` (`go vet`, `go test -race`, `govulncheck`, build 5 binary) & `scripts/loadtest/k6_smoke.js`.
  - Sinkronisasi frontend `smpn29-web` (`apiToken.ts`, `apiRequest.ts`, `useAuthSession.ts`) ke mode Bearer-only JWT.
- **Verifikasi:** `go vet ./...`, `go test ./...` (termasuk Whitebox & Blackbox AAA tests), dan build 5 binary microservice seluruhnya lulus (exit code `0`).
