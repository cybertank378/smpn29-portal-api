# MODULE_MAP.md (`smpn29-portal-api`)

- `cmd/gateway` → `pkg/gateway` — API Gateway (streaming reverse proxy, `RequestID`, `CORS`, rate limit, parallel `/health`, `/openapi.json`, `/metrics`).
- `cmd/auth-service` → `services/auth` — OIDC SSO, JWT cookie `.smpn29jkt.sch.id`, `/api/v1/admin/*`, dan `audit_logs`.
- `cmd/academic-service` → `services/academic` — `executive`, `curriculum`, `student-affairs`, `counseling` (RBAC ketat), `teacher`, `homeroom`, `student`, `parent`, dan `moodle-bridge` (Redis SWR).
- `cmd/ops-service` → `services/ops` — `public`, `cms` (cache invalidation), `administration`, `facilities`, `library`, dan Cloudflare R2 (`upload`/`stream`/`delete`).
- `cmd/worker-service` → `services/worker` — `POST /api/v1/attendance/scan`, `AttendanceWorker` (+ DLQ), `DispatcherWorker` pool (+ DLQ), `GET /api/v1/monitor` (reverse log reader + dynamic IP map).
- `pkg/{config,database,redis,response,middleware,metrics}` — shared packages lintas microservice.
