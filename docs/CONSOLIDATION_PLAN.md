# CONSOLIDATION_PLAN.md (`smpn29-portal-api`)

1. **[SELESAI]** Expose spesifikasi `GET /openapi.json` pada `cmd/gateway` (`pkg/gateway/openapi.go`) dengan skema `AuthUser`, `TrafficMonitor`, `PublicHome`, `PaginationMeta`, dan `ApiError` agar tipe TypeScript di `smpn29-portal-web` selalu sinkron otomatis (`npm run gen:api`).
2. **[SELESAI]** Satukan eksposisi metrik Prometheus (`github.com/prometheus/client_golang`) melalui `GET /metrics` pada `gateway` dan `worker-service`, serta agregasi kesehatan paralel seluruh downstream pada `GET /health`.
