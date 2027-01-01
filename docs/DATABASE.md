# DATABASE.md (`smpn29-portal-api`)

## Skema PostgreSQL 16/19 (`migrations/000001`–`000007`, **37 Tabel**)
Dikelola via `golang-migrate` (setiap migrasi memiliki pasangan `.up.sql` & `.down.sql`):

1. **Identitas, Multi-Role RBAC & Audit (`000001`, `000004`):** `users`, `roles`, `user_roles` (`user_id`, `role_id`, `scope_class_id`), `student_profiles`, `parent_student_links`, `staff_profiles`, `audit_logs`.
2. **Kurikulum, Presensi, Nilai Ujian & Kesiswaan (`000002`, `000005`, `000006`, `000007`):** `classes`, `subjects`, `schedules`, `lesson_journals`, `attendances`, `leave_requests`, `discipline_points`, `student_achievements`, `extracurriculars`, `extracurricular_members`, `teaching_documents`, `report_cards`, `exam_grades` (`PTS`/`UTS`/`PAS`/`PAT`/`UAS`/`TUGAS`), `supervision_records` (PKKS).
3. **BK, Persuratan, Approval, Sarpras & Perpustakaan (`000003`, `000006`, `000007`):** `counseling_logs` (terisolasi RBAC ketat), `counseling_referrals`, `letters` (nomor otomatis + `qr_token` unik), `approval_requests`, `assets`, `facility_tickets`, `room_bookings`, `lab_usage_logs`, `library_books`, `library_loans`.
4. **CMS Publik, Alumni, Pengaduan & PPDB/MPLS (`000004`, `000006`):** `articles`, `hero_banners`, `announcements`, `public_feedbacks`, `alumni_records`, `ppdb_mpls_records`.

## Seeder
- `migrations/seed_roles.sql` — idempoten untuk 14 role resmi sekolah (`ON CONFLICT (code) DO UPDATE`).

## Diagram Terkait
- **ERD Lengkap (37 tabel, 61 relasi FK):** [ERD.md](./ERD.md).
- **Sequence Diagram & Fishbone Diagram:** [DIAGRAMS.md](./DIAGRAMS.md).

## Connection Pooling & Backup
- Go API: PgBouncer `POOL_MODE: transaction`, `pgx.QueryExecModeExec`, `HealthCheckPeriod: 30s`, `MAX_CLIENT_CONN: 2000`, `DEFAULT_POOL_SIZE: 60–100`.
- Backup harian `.sql.gz` + checksum SHA-256 + upload ke Cloudflare R2 (`R2_BACKUP_BUCKET`).
- Catatan ISO 27001: gunakan `sslmode=require`/`verify-full` bila DB/PgBouncer berada di luar jaringan Docker privat lokal.
