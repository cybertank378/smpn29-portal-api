# TECHNICAL_DEBT.md (`smpn29-portal-api`)

Daftar status penyelesaian utang teknis (seluruh item kode lokal telah selesai):

## Sudah Selesai (`[RESOLVED]`)
- **[RESOLVED]** **Rate limiter gateway multi-replica:** `pkg/gateway/gateway.go` mendukung antarmuka `RateLimiter` terdistribusi berbasis Redis (`pkg/redis.Client.AllowRateLimit`), terhubung di `cmd/gateway/main.go` saat `REDIS_URL` dikonfigurasi, dengan *fallback* otomatis ke in-memory limiter bila Redis tidak tersedia atau mengalami gangguan.
- **[RESOLVED]** **Pembersihan folder monolit legacy:** Implementasi inti dari `internal/config/`, `internal/adapter/postgres/`, dan `internal/adapter/redis/` telah dipindahkan langsung ke `pkg/{config,database,redis}`. Seluruh entrypoint `cmd/{auth-service,academic-service,ops-service,worker-service}` sudah mengimpor `pkg/*`. Folder legacy `cmd/api/`, `cmd/worker/`, `internal/`, serta binary `bin/api.exe` dan `bin/worker.exe` telah dihapus.
- **[RESOLVED]** **Sinkronisasi autentikasi Bearer-only frontend (`smpn29-web`):** Ditambahkan `src/shared/lib/api/apiToken.ts`, diperbarui `src/shared/lib/api/apiRequest.ts` untuk otomatis menyisipkan header `Authorization: Bearer <token>` (tanpa default `credentials: "include"`), dan diperbarui `src/modules/auth/presentation/hooks/useAuthSession.ts` untuk menghapus token saat `401` maupun `logout()`.
- **[RESOLVED]** **Provider konkret `DispatcherWorker`:** `services/worker/internal/jobs/providers.go` telah mengimplementasikan dan menghubungkan ketiga handler via `SetHandlers(...)` di `services/worker/server.go`:
  - `NOTIFY_BROADCAST`: HTTP POST webhook (`NOTIFY_WEBHOOK_URL`, `NOTIFY_API_KEY`).
  - `SYNC_MOODLE_COHORT`: REST API Moodle 5.3 bawaan `core_cohort_add_cohort_members` (`MOODLE_API_URL`, `MOODLE_API_TOKEN`).
  - `GENERATE_RAPOR_PDF`: Generator PDF 1.4 ringkas (`BuildMinimalRaporPDF`) tanpa dependensi eksternal + upload ke Cloudflare R2 (`R2_*`).
- **[RESOLVED]** **Uji bounded read `reverse_reader`:** `TestReverseReader_LargeFile_BoundedRead` memverifikasi pembacaan mundur terbatas dari EOF pada file log > 10 MB secara cepat dan hemat memori.

## Membutuhkan Lingkungan Eksternal / Staging
- Pengisian nilai kredensial produksi (`NOTIFY_WEBHOOK_URL`, `NOTIFY_API_KEY`, `MOODLE_API_TOKEN`, `R2_*`) pada secret Dokploy.
- Eksekusi `scripts/loadtest/k6_smoke.js` (1.000+ VUs) — CLI `k6` belum terpasang pada mesin lokal; dijalankan pada runner staging.
- Eksekusi `govulncheck ./...` di CI GitHub Actions (`.github/workflows/ci.yml`) — CLI `govulncheck` belum terpasang pada mesin lokal.
