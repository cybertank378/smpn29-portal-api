# GEMINI.md — Panduan Konteks Khusus Gemini (`smpn29-portal-api`)

File ini menyediakan ringkasan operasional cepat agar Gemini memahami arsitektur, konvensi, dan prioritas pengembangan pada repositori Backend **`smpn29-portal-api`**.

## Ringkasan Proyek
- **Nama Aplikasi:** `smpn29-portal-api` — Core Backend API & High-Concurrency Worker (`https://api.smpn29jkt.sch.id`).
- **Runtime & Stack:** Go 1.23+, Fiber/Chi, `pgxpool` (PostgreSQL 16/19 + PgBouncer `transaction`), `go-redis` (cache & queue), Cloudflare R2 (`aws-sdk-go-v2/service/s3`), JWT (`golang-jwt/jwt/v5`), Prometheus metrics.
- **Frontend Partner:** `smpn29-portal-web` (`https://www.smpn29jkt.sch.id`).
- **LMS/CBT Partner:** Moodle 5.3 (`https://lms.smpn29jkt.sch.id`).

## Aturan Interaksi & Eksekusi
1. Gunakan Bahasa Indonesia untuk dokumentasi & komentar bisnis; Bahasa Inggris untuk simbol kode Go.
2. Data sensitif BK (`counseling_logs`) dan file privat (e-Rapor, SK GTK) wajib dilindungi RBAC ketat.
3. Tugas berat (notifikasi WA/Email, *generate* PDF e-Rapor, *burst* presensi pagi, *reverse stream* log Nginx) wajib berjalan di `cmd/worker/`.
