# AGENTS.md — Project Agent Operating Rules (`smpn29-portal-api`)

Dokumen ini mengikat seluruh AI Coding Agents (Antigravity, Gemini, Claude, dll.) yang bekerja pada repositori Backend **`smpn29-portal-api`** (Go / Golang — `https://api.smpn29jkt.sch.id`).

## 1. Sumber Kebenaran Wajib Baca
Sebelum mengubah kode, baca dokumen relevan berikut (sesuai struktur `docs/`):
1. `docs/dev/START_HERE.md` — Orientasi cepat & urutan baca dokumen.
2. `docs/RULES.md` & `docs/dev/CODING_RULES.md` — Aturan Go idiomatic, error handling, dan keamanan.
3. `docs/ARCHITECTURE.md` — Clean/Hexagonal Architecture (`domain`, `usecase`, `adapter`, `delivery/http`) dan Worker goroutines.
4. `docs/DATABASE.md` — Skema PostgreSQL, PgBouncer (`transaction` mode), dan migrasi SQL.
5. `docs/MEMORY.md` & `docs/dev/TECHNICAL_DEBT.md` — Utang teknis dan anomali.
6. `docs/dev/TASKS.md` & `docs/CONSOLIDATION_PLAN.md` — Daftar pekerjaan bertahap.

## 2. Batasan Arsitektur (Hard Constraints)
- **Clean/Hexagonal Isolation:** `internal/domain/` dilarang mengimpor framework HTTP (Fiber/Chi), `pgxpool`, `go-redis`, atau AWS SDK R2.
- **Multi-Role RBAC & Scoping:** Semua endpoint privat wajib memvalidasi JWT/OIDC serta memeriksa `user_roles` dan `scope_class_id`.
- **Anti Thundering Herd:** Seluruh pemanggilan REST API Moodle (`https://lms.smpn29jkt.sch.id`) wajib melalui Redis cache *stale-while-revalidate* (TTL 5–15 menit).
- **CORS & Cookie Lintas Subdomain:** Cookie `Domain=.smpn29jkt.sch.id; HttpOnly; SameSite=Lax; Secure`; izinkan origin `https://www.smpn29jkt.sch.id` dan `https://smpn29jkt.sch.id` dengan `AllowCredentials: true`.
- **Kontrak OpenAPI:** Setiap perubahan endpoint wajib memperbarui `/openapi.json` agar frontend `smpn29-portal-web` tetap sinkron.
