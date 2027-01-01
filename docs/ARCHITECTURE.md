# ARCHITECTURE.md — Arsitektur Backend (`smpn29-portal-api`)

## 1. Peran & Isolasi Beban
- Berjalan di `https://api.smpn29jkt.sch.id` sebagai binary Go compiled (< 25 MB image Docker Alpine).
- Database Portal terpisah dari database Moodle 5.3 LMS/CBT.
- Koneksi `pgxpool` terhubung ke PgBouncer **`POOL_MODE: transaction`** (sedangkan Moodle tetap **`session`**).

## 2. Layanan Worker (`cmd/worker/main.go`)
- **Attendance Burst Ingestion:** Menampung ribuan scan presensi pagi di Redis lalu *batch insert* ke PostgreSQL.
- **Nginx Log Reverse Streamer:** Membaca `moodle_upstream.log` (`:ro`) dari akhir file secara hemat RAM untuk `/api/v1/monitor`.
- **Async Dispatcher:** Notifikasi WhatsApp/Email massal, sinkronisasi cohort Moodle, dan pembuatan PDF e-Rapor.
