# `smpn29-portal-api` — Core Backend API & Worker (Go / Golang)

Layanan backend berkinerja tinggi untuk **Portal Super Apps SMP Negeri 29 Jakarta** (`https://api.smpn29jkt.sch.id`). Mengambil alih seluruh beban database, autentikasi SSO OIDC, Multi-Role RBAC, caching Redis (`moodle-bridge`), *streaming* dokumen **Cloudflare R2**, *burst* presensi, *reverse stream* log Nginx, serta worker notifikasi asinkron.

## Struktur Direktori
```text
cmd/
├── api/main.go          # REST API Server (Fiber/Chi) -> api.smpn29jkt.sch.id
└── worker/main.go       # Background worker (Notif WA/Email, PDF, Sync Moodle, Log Monitor)
internal/
├── config/              # Load ENV
├── domain/              # Struct entitas & interface
├── usecase/             # Logika bisnis per modul sekolah
├── adapter/             # postgres (pgxpool), redis, r2, moodle
├── delivery/http/       # Handler, middleware Auth/RBAC/CORS, OpenAPI
└── metrics/             # Prometheus /health & /metrics
```

## Menjalankan Secara Lokal
```bash
cp .env.example .env
go mod download
go run ./cmd/api
```

## Indeks Dokumentasi
- **Root:** `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `README.md`
- **`docs/`:** `ARCHITECTURE.md`, `CONSOLIDATION_PLAN.md`, `DATABASE.md`, `DECISIONS.md`, `DEPLOYMENT.md`, `DESIGN.md`, `MEMORY.md`, `PHASES.md`, `PRD.md`, `PRODUCTION_DEPLOYMENT_RULES.md`, `RULES.md`
- **`docs/dev/`:** `START_HERE.md`, `PROJECT_CONTEXT.md`, `CURRENT_STATE.md`, `MODULE_MAP.md`, `CODING_RULES.md`, `STANDING_RULES.md`, `TASKS.md`, `TECHNICAL_DEBT.md`, `RESOLVED.md`, `KNOWN_ISSUES.md`
