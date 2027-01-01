# RESOLVED.md (`smpn29-portal-api`)

- **[RESOLVED]** Arsitektur backend dipisahkan dari Next.js agar RAM/CPU server lebih efisien.
- **[RESOLVED]** Penamaan service resmi ditetapkan `smpn29-portal-api` (`gateway`) dan `smpn29-portal-worker`.
- **[RESOLVED]** Mapping IP worker Docker pada `/api/v1/monitor` kini dinamis melalui ENV `MOODLE_WORKER_MAP` / `WORKER_IP_MAP`.
- **[RESOLVED]** Pengabaian error cache Redis di `internal/delivery/http/public_handler.go` telah diganti dengan logging eksplisit `slog.Warn`.
- **[RESOLVED]** Seluruh microservice (`auth-service`, `academic-service`, `ops-service`, `worker-service`) telah disatukan di belakang `cmd/gateway` (`pkg/gateway`) dengan proxy streaming, agregasi `/health`, `/openapi.json`, `/metrics`, dan `docker-compose.api.yml` siap Dokploy.
