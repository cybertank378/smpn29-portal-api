# Audit Master Data (Single Source of Truth / SSOT) — `smpn29-portal-api`

**Tanggal Audit:** 2 Januari 2027  
**Cakupan:** 21 migrasi SQL (`migrations/000001`–`000021`, total **57 tabel**), [ERD.md](../ERD.md), seluruh `services/*/internal/domain/*.go`, `services/*/internal/delivery/http/*.go`, dan [openapi.go](../../pkg/gateway/openapi.go).  
**Sifat Audit:** *Read-only* (tidak ada perubahan kode produksi pada tahap ini).

> [!WARNING]
> **Temuan Dokumentasi:** [ERD.md](../ERD.md) masih tertinggal di migrasi `000001`–`000007` (**37 tabel**), belum mencakup 20 tabel baru dari migrasi `000008`–`000021` (`academic_years`, `academic_calendar_events`, `notifications`, `duty_teacher_schedules`, `teacher_absences`, `student_gate_passes`, `duty_logs`, `teaching_assignments`, `exam_schedules`, `student_discipline_actions`, `extracurricular_attendances`, `extracurricular_grades`, `student_events`, `student_mutations`, `incoming_letters`, `letter_dispositions`, `budget_plans`, `cash_transactions`, `disbursement_requests`, `spj_documents`).

---

## 1. Inventaris Master Data & Pemilik Tunggal (Data Ownership Matrix)

| Nama Entitas | Tabel DB | Microservice Pemilik | Role Pengelola (Write) | Status CRUD Saat Ini |
|---|---|---|---|---|
| **Pengguna (Identitas)** | `users` | `auth-service` | `ADMIN` (`admin:manage`) + OIDC sync | **Parsial:** `GET`, `GET /:id`, `PATCH /:id/status` (tanpa create/update profil/delete manual; sync via OIDC/Moodle). |
| **Role & Hak Akses** | `roles` | `auth-service` | `ADMIN` / Seed SQL (`seed_roles.sql`) | **Read-only via API:** `GET /api/v1/admin/roles` (assign/revoke ada di `user_roles`). |
| **Data Induk Siswa** | `student_profiles` | `ops-service` | `ADMIN_STAFF` (`students.manage`) | **Lengkap:** `GET`, `POST`, `POST /bulk`, `GET /export`, `PATCH /:id`, `DELETE /:id` (`/api/v1/administration/students*`). |
| **Data Induk SDM/GTK** | `staff_profiles` | `ops-service` | `ADMIN_STAFF` (`staff.manage`) | **Lengkap:** `GET`, `POST`, `POST /bulk`, `GET /export`, `PATCH /:id`, `DELETE /:id` (`/api/v1/administration/staff*`). |
| **Tahun Ajaran & Semester** | `academic_years` | `academic-service` | `VICE_PRINCIPAL_CURRICULUM` (`curriculum.manage`) | **Parsial:** `GET`, `POST`, `PATCH /:id/activate` (belum ada `PATCH /:id` edit tanggal/nama dan `DELETE /:id`). |
| **Kelas / Rombel** | `classes` | `academic-service` | `VICE_PRINCIPAL_CURRICULUM` (`curriculum.manage`) | **Lengkap:** `GET`, `POST`, `PATCH /:id`, `DELETE /:id`, `POST /promote` (`/api/v1/curriculum/classes*`). |
| **Mata Pelajaran** | `subjects` | `academic-service` | `VICE_PRINCIPAL_CURRICULUM` (`curriculum.manage`) | **Lengkap:** `GET`, `POST`, `PATCH /:id`, `DELETE /:id` (`/api/v1/curriculum/subjects*`). |
| **Ruangan & Laboratorium** | *(Belum ada)* | `ops-service` *(rekomendasi)* | `VICE_PRINCIPAL_FACILITIES` / `LAB_STAFF` | **Belum Ada:** Nama ruangan/lab masih berupa teks bebas di 7 tabel berbeda. |
| **Aset & Inventaris** | `assets` | `ops-service` | `VICE_PRINCIPAL_FACILITIES` / `LAB_STAFF` (`assets.manage`) | **Lengkap:** `GET`, `POST`, `PATCH /:id`, `DELETE /:id` (`/api/v1/facilities/assets*`). |
| **Ekstrakurikuler** | `extracurriculars` | `academic-service` | `VICE_PRINCIPAL_STUDENT_AFFAIRS` (`extracurriculars.manage`) | **Lengkap** di `/api/v1/student-affairs/extracurriculars*` (+ anggota, presensi, predikat, dan pendaftaran mandiri siswa). |
| **Katalog Buku** | `library_books` | `ops-service` | `LIBRARIAN` (`library.manage`) | **Lengkap:** `GET`, `POST`, `POST /bulk`, `GET /export`, `PATCH /:id`, `DELETE /:id` (`/api/v1/library/books*`). |
| **Pagu RKAS (Anggaran)** | `budget_plans` | `ops-service` | `TREASURER` (`finance.manage`) | **Lengkap:** `GET`, `POST`, `POST /import`, `PATCH /:id`, `DELETE /:id` (`/api/v1/finance/budgets*`). |

**Catatan Pemisahan Lintas Service (Dual-Read/Write Risk):**
- `student_profiles` dan `staff_profiles` dikelola (`WRITE`) oleh `ops-service`, tetapi dibaca langsung (`READ`) dari database PostgreSQL yang sama oleh `academic-service` dan `auth-service`. Tidak ada masalah fungsional selama berbagi 1 DB, namun aturan validasi status (`ACTIVE`, `GRADUATED`, `TRANSFERRED`, `INACTIVE`) wajib tetap konsisten.

---

## 2. Deteksi Duplikasi & Free-Text (Anti-Pattern)

### 2.1 `academic_year VARCHAR(16)` Tanpa Foreign Key ke `academic_years` (**13 Tabel**)
Seluruh tabel di bawah ini menyimpan string bebas `academic_year VARCHAR(16)` alih-alih merujuk ke `academic_years(id)` atau minimal `REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT`:

| Tabel | Migrasi | Risiko Tidak Sinkron |
|---|---|---|
| `classes` | `000002` | Salah ketik format (`2026/2027` vs `2026-2027`) memecah daftar rombel. |
| `schedules` | `000002` | Jadwal bisa memakai tahun ajaran yang belum dibuat/berbeda dari `classes`. |
| `extracurricular_members` | `000002` | Keanggotaan ganda jika penulisan tahun ajaran berbeda spasi/tanda hubung. |
| `teaching_documents` | `000002` | Perangkat ajar gagal terhitung di dashboard kurikulum. |
| `report_cards` | `000002` | e-Rapor tidak muncul di filter semester aktif. |
| `exam_grades` | `000005` | Nilai ujian terpisah dari tahun ajaran `report_cards`. |
| `ppdb_mpls_records` | `000006` | Rekap tahunan PPDB/MPLS berpotensi tidak cocok. |
| `supervision_records` | `000007` | Supervisi/PKKS sulit dikonsolidasi per siklus tahun ajaran. |
| `academic_calendar_events` | `000010` | Kalender akademik bisa lepas dari `academic_years`. |
| `duty_teacher_schedules` | `000012` | Jadwal guru piket bisa tidak terbaca pada tahun aktif. |
| `teaching_assignments` | `000013` | Hitungan beban JP per guru menjadi tidak akurat jika format beda. |
| `exam_schedules` | `000014` | Jadwal ujian terpisah dari siklus tahun ajaran aktif. |
| `extracurricular_grades` | `000016` | Nilai predikat ekskul berisiko tidak sinkron saat cetak e-Rapor. |

### 2.2 Ketiadaan Tabel Master `rooms` (**7 Tabel Free-Text**)
Tidak ada tabel `rooms` di seluruh migrasi `000001`–`000021`. Lokasi ruangan dan laboratorium disimpan sebagai teks bebas dengan **panjang kolom berbeda-beda**:

| Tabel | Kolom & Tipe | Migrasi | Dampak Anti-Pattern |
|---|---|---|---|
| `schedules` | `room_name VARCHAR(64)` | `000002` | Deteksi bentrok ruang (`HasScheduleConflict`) gagal jika ditulis `"Lab IPA"` vs `"Lab. IPA"`. |
| `exam_schedules` | `room_name VARCHAR(64)` | `000014` | Validasi anti-bentrok pengawas/ruang ujian rentan *bypass* karena typo. |
| `room_bookings` | `room_name VARCHAR(128)` | `000003` | `HasRoomBookingConflict` tidak mendeteksi bentrok dengan `schedules` maupun variasi penulisan. |
| `lab_usage_logs` | `lab_name VARCHAR(128)` | `000007` | Filter `?labName=` tidak konsisten; laporan utilisasi lab terfragmentasi. |
| `assets` | `location VARCHAR(128)` | `000003` | Inventaris aset per ruangan tidak terikat ke master ruang. |
| `facility_tickets` | `location VARCHAR(128)` | `000003` | Riwayat kerusakan per ruang tidak bisa diagregasi akurat. |
| `student_events` | `location VARCHAR(120)` | `000017` | Tidak terhubung ke `room_bookings` sehingga rawan bentrok pemakaian aula/lapangan. |

### 2.3 Duplikasi Kolom Teks Bebas Lainnya
- **`full_name` & `nisn` di luar `users`/`student_profiles`:**
  - `alumni_records` (`000004`): menyimpan `full_name VARCHAR(255)` dan `nisn VARCHAR(20)` tanpa relasi opsional `student_profile_id`.
  - `ppdb_mpls_records` (`000006`): menyimpan `full_name VARCHAR(255)` dan `nisn VARCHAR(20)` tanpa relasi ke `student_profiles` saat status berubah menjadi aktif/terverifikasi.
- **`library_books.shelf_location VARCHAR(64)`** (`000003`): lokasi rak berupa teks bebas (masih dapat diterima untuk skala sekolah, namun disarankan standarisasi kode rak di validasi aplikasi).
- **`cash_transactions.fund_source VARCHAR(32)`** (`000020`): menduplikasi `budget_plans.fund_source` saat `budget_plan_id` terisi; berisiko tidak sinkron bila `fund_source` transaksi berbeda dengan pos RKAS rujukannya.
- **`attendances.class_id`** (`000002`), **`report_cards.class_id`** (`000002`), **`exam_grades.class_id`** (`000005`): snapshot historis kelas saat transaksi terjadi. *Ini bukan duplikasi buruk* (justru diperlukan untuk riwayat kelas saat siswa naik kelas), **asalkan** `ON DELETE RESTRICT` dipasang pada FK ke `classes`.
- **Struct `domain/*.go`:**
  - `ScheduleItem.RoomName *string` ([academic.go](../../services/academic/internal/domain/academic.go)), `AssetRecord.Location`, `FacilityTicket.Location`, `RoomBooking.RoomName`, `CreateBookingInput.RoomName` ([ops.go](../../services/ops/internal/domain/ops.go)) semuanya menerima string mentah tanpa `roomId`.

---

## 3. Audit Integritas Referensi & Traceability (Pelacakan Sumber Error)

### 3.1 Perilaku `FOREIGN KEY` (`ON DELETE`) pada Tabel Master
| Relasi Master Data | Perilaku Saat Ini | Risiko / Evaluasi |
|---|---|---|
| `subjects` ← `schedules`, `teaching_documents`, `exam_grades`, `teaching_assignments`, `exam_schedules` | `ON DELETE RESTRICT` | **Baik.** Mencegah mapel terhapus saat masih digunakan transaksi. |
| `users` ← `schedules`, `lesson_journals`, `leave_requests`, `discipline_points`, `teaching_documents`, `counseling_logs`, `letters`, `approval_requests`, `facility_tickets`, `room_bookings`, `library_loans`, `counseling_referrals`, `supervision_records`, `teacher_absences`, `teaching_assignments`, `letter_dispositions`, `disbursement_requests` | `ON DELETE RESTRICT` | **Baik** untuk mayoritas transaksi. |
| `library_books` ← `library_loans` | `ON DELETE RESTRICT` | **Baik.** |
| `budget_plans` ← `disbursement_requests` | `ON DELETE RESTRICT` | **Baik.** |
| `budget_plans` ← `cash_transactions` | **`ON DELETE SET NULL`** (`000020`) | **Berisiko.** Pos RKAS bisa terhapus padahal ada transaksi BKU historis; relasi anggaran menjadi yatim. |
| `classes` ← `schedules`, `teaching_assignments` | **`ON DELETE CASCADE`** (`000002`, `000013`) | **Berisiko Tinggi.** Menghapus 1 kelas ikut menghapus seluruh jadwal & `lesson_journals` (cascade berlapis!) serta SK mengajar. |
| `student_profiles` ← `attendances`, `leave_requests`, `discipline_points`, `extracurricular_members`, `report_cards`, `counseling_logs`, `exam_grades`, `student_achievements`, `counseling_referrals`, `student_gate_passes`, `student_discipline_actions`, `extracurricular_attendances`, `extracurricular_grades`, `student_mutations` | **`ON DELETE CASCADE`** | **Berisiko Tinggi.** Hard delete 1 siswa (`DELETE /api/v1/administration/students/:id`) menghapus seluruh riwayat presensi, nilai, e-Rapor, poin kedisiplinan, catatan BK, dan mutasi secara permanen. |
| `extracurriculars` ← `extracurricular_members`, `extracurricular_attendances`, `extracurricular_grades` | **`ON DELETE CASCADE`** (`000002`, `000016`) | **Berisiko.** Menghapus ekskul menghilangkan seluruh nilai predikat & presensi historis. |
| `academic_years` ← 13 tabel | **Tidak ada FK** | **Kritis.** Tidak ada perlindungan integritas di level DB. |
| `rooms` ← 7 tabel | **Tabel belum ada** | **Kritis.** |

> [!CAUTION]
> **Rekomendasi Utama:** Gunakan mekanisme **soft-delete / nonaktif (`is_active = false` atau `status = 'INACTIVE'`)** pada `students`, `classes`, `extracurriculars`, `users`, dan `budget_plans`, serta ubah `ON DELETE CASCADE` menjadi `ON DELETE RESTRICT` pada tabel transaksi historis.

### 3.2 Kolom Audit (`created_by`, `updated_by`, `created_at`, `updated_at`)
| Tabel Master Data | `created_at` | `updated_at` (+ trigger) | `created_by` | `updated_by` |
|---|---|---|---|---|
| `users` | Ada | Ada (trigger) | **Tidak ada** | **Tidak ada** |
| `roles` | Ada | **Tidak ada** | **Tidak ada** | **Tidak ada** |
| `student_profiles` | Ada | Ada (trigger) | **Tidak ada** | **Tidak ada** |
| `staff_profiles` | Ada | Ada (trigger) | **Tidak ada** | **Tidak ada** |
| `academic_years` | Ada | Ada (trigger) | **Tidak ada** | **Tidak ada** |
| `classes` | Ada | Ada (trigger) | **Tidak ada** | **Tidak ada** |
| `subjects` | Ada | Ada (trigger) | **Tidak ada** | **Tidak ada** |
| `extracurriculars` | Ada | Ada (trigger) | **Tidak ada** | **Tidak ada** |
| `assets` | Ada | Ada (trigger) | **Tidak ada** | **Tidak ada** |
| `library_books` | Ada | Ada (trigger) | **Tidak ada** | **Tidak ada** |
| `budget_plans` | Ada | Ada (**tanpa trigger** `set_updated_at`) | Ada | **Tidak ada** |

### 3.3 Cakupan Pencatatan ke `audit_logs`
Hasil pencarian `audit_logs` / `RecordAuditLog` di seluruh `services/`:
- **`services/auth`:** **SUDAH AKTIF** (`auth_repo.go:125`, `auth_service.go:91,132`, `admin_handler.go:187`) untuk event login/logout dan mutasi admin RBAC.
- **`services/academic`:** **0% tercakup.** Mutasi pada `academic_years`, `classes`, `subjects`, `extracurriculars`, `schedules`, `exam_grades`, dan `classes/promote` **tidak tercatat** di `audit_logs`.
- **`services/ops`:** **0% tercakup.** Mutasi pada `student_profiles`, `staff_profiles`, `assets`, `library_books`, `budget_plans`, `student_mutations`, `disbursement_requests`, dan `letters` **tidak tercatat** di `audit_logs`.

Jika terjadi perubahan data salah (mis. nilai kelas berubah, siswa terhapus, atau pagu RKAS diedit), saat ini **tidak ada jejak aktor (`actor_id`), waktu, maupun `old_data`/`new_data`** di `audit_logs` di luar `auth-service`.

---

## 4. Audit Endpoint Lookup / Reusable Dropdown

Saat ini **belum ada** namespace `/api/v1/master/*` maupun `/api/v1/lookup/*` pada `gateway` maupun microservice mana pun.

| Kebutuhan Dropdown Frontend | Kondisi Endpoint Saat Ini | Celah / Kekurangan |
|---|---|---|
| **Tahun Ajaran Aktif** | `GET /api/v1/curriculum/academic-years` (`requireAuth`) | Belum ada `GET /api/v1/master/academic-years/active` ter-cache Redis (TTL 15 menit) agar frontend tidak perlu memfilter seluruh array di sisi klien. |
| **Daftar Kelas / Rombel** | `GET /api/v1/curriculum/classes?academicYear=...` (`requireAuth`) | Belum menggunakan cache Redis; masih mengembalikan field penuh (bisa diperingan dengan format `{ id, name, gradeLevel, academicYear }`). |
| **Daftar Mata Pelajaran** | `GET /api/v1/curriculum/subjects?activeOnly=true` (`requireAuth`) | Belum menggunakan cache Redis; dapat di-reuse sebagai lookup global `/api/v1/master/subjects`. |
| **Daftar Guru / GTK (Pengawas, Wali Kelas, Pembina, Disposisi)** | `GET /api/v1/administration/staff` (**terkunci `staff.manage`**) | **Celah RBAC:** Wakasek Kurikulum, Kesiswaan, Kepala Sekolah (disposisi surat), dan Sarpras tidak bisa memuat dropdown daftar guru tanpa izin `staff.manage`. |
| **Daftar Siswa Ringkas (Autocomplete)** | `GET /api/v1/administration/students` (**terkunci `students.manage`**) | **Celah RBAC:** Guru (input poin/rujukan BK), Guru Piket (izin gerbang), Pustakawan (peminjaman), dan Konselor membutuhkan lookup ringkas `{ id, nis, fullName, className }` tanpa data sensitif alamat/kontak. |
| **Daftar Ruangan & Lab** | **Belum ada** | Dibutuhkan oleh Kurikulum (`schedules`, `exam_schedules`), Sarpras (`room_bookings`, `assets`, `facility_tickets`), Laboran (`lab_usage_logs`), dan Kesiswaan (`student_events`). |
| **Daftar Ekstrakurikuler Aktif** | `GET /api/v1/student-affairs/extracurriculars` / `GET /api/v1/student/extracurriculars/available` | Belum terstandarisasi di lookup lintas role dengan cache Redis. |
| **Daftar Pos RKAS Aktif** | `GET /api/v1/finance/budgets` (**terkunci `finance.read`/`finance.manage`**) | **Celah RBAC:** Guru/Wakasek/Panitia yang hendak mengajukan dana (`POST /api/v1/finance/disbursements`) tidak dapat memuat dropdown pos RKAS yang tersedia. |

---

## 5. Rencana Aksi Prioritas

### P0 — Kritis (Mencegah Kehilangan Data & Ketidaksinkronan Fatal)
1. **Hentikan risiko penghapusan berantai (`ON DELETE CASCADE`):**
   - Buat migrasi baru yang mengubah FK transaksi historis (`attendances`, `exam_grades`, `report_cards`, `discipline_points`, `counseling_logs`, `student_mutations`, `schedules`, `teaching_assignments`, `cash_transactions`) ke `ON DELETE RESTRICT`.
   - Ubah endpoint `DELETE` pada `students`, `staff`, `classes`, `extracurriculars`, dan `budget_plans` agar menolak penghapusan jika masih berelasi (kembalikan `409 CONFLICT`) dan arahkan ke soft-deactivate (`is_active = false` / `status = 'INACTIVE'`).
2. **Standarisasi Audit Trail Terpusat (`pkg/audit`):**
   - Ekstrak helper `RecordAuditLog` dari `services/auth` ke shared package `pkg/audit`.
   - Wajibkan pencatatan `actor_id`, `action`, `entity_type`, `entity_id`, `old_data`, dan `new_data` ke `audit_logs` pada setiap mutasi Master Data di `services/academic` dan `services/ops`.
3. **Buat Tabel Master `rooms` (SSOT Ruangan & Lab):**
   - Buat migrasi `rooms` (`id`, `code UNIQUE`, `name`, `room_type`: `CLASSROOM|LAB|HALL|OFFICE|FIELD|OTHER`, `capacity`, `building`, `is_active`, kolom audit).
   - Tambahkan kolom nullable `room_id UUID REFERENCES rooms(id) ON DELETE RESTRICT` ke `schedules`, `exam_schedules`, `room_bookings`, `lab_usage_logs`, `assets`, `facility_tickets`, dan `student_events` (strategi *expand-and-contract* agar kompatibel mundur).

### P1 — Penting (Integritas Referensi & Reusable Dropdown)
4. **Kaitkan 13 tabel `academic_year` ke `academic_years`:**
   - Tambahkan FK `REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT` (setelah backfill nilai `academic_year` eksisting ke `academic_years`), atau migrasikan bertahap ke `academic_year_id`.
   - Lengkapi `PATCH /api/v1/curriculum/academic-years/:id` untuk edit `start_date`/`end_date`.
5. **Tambahkan Endpoint Lookup Lintas Role dengan Cache Redis (`/api/v1/master/*`):**
   - `GET /api/v1/master/academic-years/active`
   - `GET /api/v1/master/classes`
   - `GET /api/v1/master/subjects`
   - `GET /api/v1/master/rooms`
   - `GET /api/v1/master/teachers` (ringkas: `{ id, fullName, nip }` untuk semua staf berwenang)
   - `GET /api/v1/master/students` (ringkas: `{ id, nis, fullName, classId, className }`, berpaginasi & filter `search`/`classId`)
   - `GET /api/v1/master/budgets` (ringkas: `{ id, fiscalYear, fundSource, accountCode, activityName, remainingAmount }` untuk pengusul dana)
   - Terapkan cache Redis (TTL 5–15 menit) dan invalidasi otomatis saat mutasi master data terjadi.
6. **Sinkronisasi `cash_transactions.fund_source`:**
   - Jika `budget_plan_id` diisi pada `POST/PATCH /api/v1/finance/transactions`, paksa nilai `fund_source` otomatis diturunkan dari `budget_plans.fund_source`.

### P2 — Peningkatan (Kelengkapan Audit & Dokumentasi)
7. **Lengkapi kolom `created_by`, `updated_by`, dan trigger `set_updated_at`:**
   - Tambahkan `created_by` & `updated_by` (`UUID REFERENCES users(id) ON DELETE SET NULL`) ke `users`, `student_profiles`, `staff_profiles`, `academic_years`, `classes`, `subjects`, `extracurriculars`, `assets`, `library_books`, dan `budget_plans`.
   - Pasang trigger `trg_budget_plans_updated_at` pada `budget_plans` dan kolom `updated_at` pada `roles`.
8. **Hubungkan `ppdb_mpls_records` & `alumni_records` ke `student_profiles`:**
   - Tambahkan kolom opsional `student_profile_id UUID REFERENCES student_profiles(id) ON DELETE SET NULL` agar riwayat siswa dari PPDB → Aktif → Alumni terhubung utuh dalam satu identitas.
9. **Perbarui `docs/ERD.md`:**
   - Regenerasi diagram Mermaid ERD agar mencakup seluruh **57 tabel** (`000001`–`000021`), bukan hanya 37 tabel (`000001`–`000007`).
