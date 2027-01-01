# DEPLOYMENT.md (`smpn29-portal-api`)

- **Domain Traefik:** `api.smpn29jkt.sch.id` → container **`smpn29-portal-api`** (`gateway`, port `8080`).
- **Docker Multi-Stage:** `golang:1.26-alpine` → `alpine:3.20` (non-root user, `ca-certificates`, `tzdata`, target < 25 MB) dengan build arg `SERVICE`:
  - `gateway`, `auth-service`, `academic-service`, `ops-service`, `worker-service`.
- **Dokploy Compose (`docker-compose.api.yml`):**
  - `smpn29-portal-api` (`8080`)
  - `smpn29-auth-svc` (`8081`)
  - `smpn29-academic-svc` (`8082`)
  - `smpn29-ops-svc` (`8083`)
  - `smpn29-portal-worker` (`8084`, mount `${NGINX_LOG_HOST_PATH}:/var/log/nginx/moodle_upstream.log:ro`)
  - Seluruh service terhubung pada jaringan `dokploy-network` (external) agar `smpn29-portal-web` dapat mengakses `http://smpn29-portal-api:8080`.
- **Observability & Kontrak:**
  - `GET /health` (cek paralel seluruh downstream dengan timeout 2 detik).
  - `GET /metrics` (Prometheus `prometheus/client_golang`).
  - `GET /openapi.json` (agregasi OpenAPI 3.0.3 untuk `npm run gen:api`).
