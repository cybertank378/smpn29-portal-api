# DECISIONS.md (`smpn29-portal-api`)

## ADR-BE-001: Go (Golang) sebagai Core Backend & Worker
- **Keputusan:** Menggantikan lapisan API/DB Next.js dengan binary Go (`Fiber/Chi` + `pgxpool`).
- **Alasan:** Hemat RAM, goroutine ideal untuk *burst* presensi & *reverse stream* log Nginx, dan tidak memblokir Frontend.

## ADR-BE-002: Multi-Role RBAC (`user_roles` + `scope_class_id`)
- **Keputusan:** Satu akun SSO bisa memegang banyak jabatan sekolah sekaligus.
