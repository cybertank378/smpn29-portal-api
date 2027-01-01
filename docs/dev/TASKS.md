# TASKS.md (`smpn29-portal-api`)

- [x] Finalisasi struktur dokumentasi terpisah Backend (`smpn29-portal-api`).
- [x] Inisialisasi `go.mod`, Fiber/Chi, `pgxpool`, dan `go-redis`.
- [x] Buat migrasi PostgreSQL (`golang-migrate`) untuk seluruh tabel inti.
- [x] Implementasi SSO OIDC callback, JWT cookie `.smpn29jkt.sch.id`, dan RBAC middleware.
- [x] Implementasi `moodle-bridge` (Redis cache) & streaming R2 (`/api/v1/files/:id`).
- [x] Implementasi `cmd/worker` (burst presensi, WA/Email, PDF e-Rapor, reverse stream log Nginx).
- [x] Expose `/openapi.json` & `/metrics` (Prometheus).
- [x] Ekstraksi microservice `services/auth` (`cmd/auth-service`) dan shared middleware `pkg/middleware/auth.go`.
- [x] Ekstraksi microservice `services/academic` (`cmd/academic-service`) — `executive`, `curriculum`, `studentaffairs`, `counseling` (RBAC ketat), dan `moodle-bridge` (Redis SWR).
- [x] Ekstraksi microservice `services/ops` (`cmd/ops-service`) — `cms`, `administration`, `facilities`, `library`, dan Cloudflare R2 (`GET /api/v1/files/:id`).
- [x] Ekstraksi microservice `services/worker` (`cmd/worker-service`) — reverse log reader dengan `MOODLE_WORKER_MAP`, attendance burst consumer, async dispatcher (WA/Email, cohort sync, PDF e-Rapor), `/api/v1/monitor`, dan `/metrics`.
- [x] API Gateway (`cmd/gateway`), agregasi `/openapi.json`, `/metrics`, `Dockerfile` multi-stage (`ARG SERVICE`), dan `docker-compose.yml`.
- [x] Shared package `pkg/{config,database,redis,response,middleware,metrics}` dan endpoint `/api/v1/admin/*` RBAC & audit logs di `auth-service`.
- [x] Perluasan `academic-service`: `teacher`, `homeroom` (scoped), `student`, `parent` (verifikasi `parent_student_links`), `counseling/at-risk`, `moodle-bridge/grades`, dan unit test SWR.
- [x] Perluasan `ops-service`: endpoint publik lengkap + verifikasi QR surat, CMS dengan cache invalidation Redis, sirkulasi perpustakaan, R2 upload/delete, dan unit test.
- [x] Perluasan `worker-service`: `domain/worker.go`, `POST /api/v1/attendance/scan`, `AttendanceWorker` (+ DLQ), `DispatcherWorker` pool (retry eksponensial + DLQ), graceful missing log, dan unit test.
- [x] Finalisasi `cmd/gateway` (`pkg/gateway`): streaming reverse proxy 100% endpoint, parallel `/health`, `/openapi.json`, `/metrics` Prometheus, `docker-compose.api.yml` Dokploy, dan unit test.
