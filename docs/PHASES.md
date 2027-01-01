# PHASES.md (`smpn29-portal-api`)

- **Fase 1:** Inisialisasi Go module, koneksi `pgxpool` + Redis, migrasi DB, dan endpoint publik CMS.
- **Fase 2:** Callback OIDC SSO (`sso.smpn29jkt.sch.id`), JWT cookie lintas subdomain, dan Multi-Role RBAC middleware.
- **Fase 3:** Adapter `moodle-bridge` (Redis cache), streaming R2 (`/api/v1/files/:id`), dan endpoint OpenAPI.
- **Fase 4:** Worker `cmd/worker` (burst presensi, notif WA/Email, PDF e-Rapor, reverse stream log Nginx).
- **Fase 5:** Uji beban k6 (1.000+ VUs) & Prometheus/Grafana metrics.
