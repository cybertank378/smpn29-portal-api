# Audit RBAC & Kesiapan Database-Driven Role Management — `smpn29-portal-api`

**Tanggal Audit:** 2 Januari 2027  
**Cakupan:** [000001_identity_rbac.up.sql](../../migrations/000001_identity_rbac.up.sql), [seed_roles.sql](../../migrations/seed_roles.sql), [auth.go (middleware)](../../pkg/middleware/auth.go), [auth.go (domain)](../../services/auth/internal/domain/auth.go), [moodle_sync.go](../../services/auth/internal/domain/moodle_sync.go), [academic.go](../../services/academic/internal/domain/academic.go), [ops.go](../../services/ops/internal/domain/ops.go), serta seluruh handler `services/*`.  
**Sifat Audit:** *Read-only* (tidak ada perubahan kode produksi pada tahap ini).

---

## 1. Inventaris Seluruh Permission yang Dipakai di Kode

### 1.1 Permission yang Aktif Diperiksa oleh Handler (`RequirePermission` / `HasPermission`)
Total **21 string unik** ditemukan di seluruh middleware & handler (`auth`, `academic`, `ops`, `worker`):

| String Permission | Layanan / Lokasi Utama | Format | Rekomendasi Baku (`resource.action`) |
|---|---|---|---|
| `*` | `auth`, `academic`, `ops`, `pkg/middleware` | Wildcard | `*` *(khusus `ADMIN`, tidak boleh mem-bypass BK)* |
| `admin:manage` | `auth` (`admin_handler.go:30`), `worker` (`dlq_handler.go:15`) | **`:` (Inkonsisten)** | **`admin.manage`** |
| `admin:monitor` | `worker` (`handler.go:65`) | **`:` (Inkonsisten)** | **`admin.monitor`** |
| `approvals.manage` | `academic` (`handler.go`, `roles_complete_handler.go`), `ops` (`incoming_letters_handler.go`) | `.` | `approvals.manage` |
| `assets.manage` | `ops` (`roles_complete_handler.go`) | `.` | `assets.manage` |
| `attendance.write` | `academic` (`handler.go`, `extended_handler.go`) | `.` | `attendance.write` |
| `bookings.manage` | `ops` (`roles_complete_handler.go`) | `.` | `bookings.manage` |
| `class.all` | `academic` (`extended_handler.go`), `pkg/middleware` (`auth.go:50`) | `.` | `class.all` |
| `cms.manage` | `ops` (`roles_complete_handler.go`) | `.` | `cms.manage` |
| `curriculum.manage` | `academic` (`calendar`, `curriculum_control`, `master_data`, `duty_teacher`, `extended`) | `.` | `curriculum.manage` |
| `discipline.manage` | `academic` (`discipline_actions`, `extended`, `student_affairs`) | `.` | `discipline.manage` |
| `executive.view` | `academic` (`handler.go`, `roles_complete_handler.go`, `duty_teacher_handler.go`) | `.` | `executive.view` |
| `extracurriculars.manage` | `academic` (`extended`, `extracurricular_records`, `student_affairs`) | `.` | `extracurriculars.manage` |
| `facilities.manage` | `ops` (`roles_complete_handler.go`, `rooms_handler.go`) | `.` | `facilities.manage` |
| `finance.manage` | `ops` (`finance_*_handler.go`) | `.` | `finance.manage` |
| `finance.read` | `ops` (`finance_*_handler.go`) | `.` | `finance.read` |
| `letters.manage` | `ops` (`handler.go`, `incoming_letters_handler.go`, `roles_complete_handler.go`) | `.` | `letters.manage` |
| `library.manage` | `ops` (`roles_complete_handler.go`) | `.` | `library.manage` |
| `schedules.manage` | `academic` (`handler`, `duty_teacher`, `exam_schedules`, `roles_complete`) | `.` | `schedules.manage` |
| `staff.manage` | `ops` (`roles_complete_handler.go`, `tu_mutations_handler.go`) | `.` | `staff.manage` |
| `students.manage` | `academic` (`duty_teacher`), `ops` (`roles_complete`, `tu_mutations`) | `.` | `students.manage` |

### 1.2 Inkonsistensi Penamaan (`:` vs `.`)
1. **`admin:manage` vs `admin.manage`** dan **`admin:monitor` vs `admin.monitor`:** hanya 2 permission ini yang menggunakan pemisah titik dua (`:`), sedangkan 18 permission lainnya memakai titik (`.`).
2. **`CanAccessCounseling`** ([academic.go:239-242](../../services/academic/internal/domain/academic.go#L239-L242)) menerima **empat** variasi sekaligus: `counseling.read`, `counseling.write`, `counseling:read`, dan `counseling:write`.
3. **Standar Baku yang Direkomendasikan:** gunakan **`resource.action`** huruf kecil dengan titik (contoh: `admin.manage`, `admin.monitor`, `counseling.read`, `counseling.write`). Saat migrasi, `HasPermission` dapat sementara menormalisasi `:` → `.` selama transisi token lama (masa transisi maks 1x TTL JWT).

### 1.3 Permission di `rolePermissionsMap` yang Belum Dipakai di Handler
Terdaftar di [auth.go](../../services/auth/internal/domain/auth.go#L159-L175), tetapi tidak pernah dipanggil lewat `RequirePermission(...)`:
- `dashboard.view`
- `schedules.read`
- `journals.write`
- `documents.write`
- `class.read`
- `reports.view`
- `feedbacks.manage`
- `alumni.manage`
- `profile.read`
- `attendance.read`
- `reports.read`
- `children.read`

---

## 2. Deteksi Hardcoded Role Checks

Ditemukan **4 file** dengan pengecekan nama role secara langsung (`slices.Contains(roles, "...")`):

| Lokasi | Kode Role yang Di-Hardcode | Dampak Jika Ada Custom Role dari Frontend |
|---|---|---|
| [academic.go:236](../../services/academic/internal/domain/academic.go#L236) | `COUNSELOR` | Custom role yang diberi izin `counseling.read`/`counseling.write` tetap lolos (karena fallback ke `permissions`), tetapi hardcode `COUNSELOR` mengikat kebijakan privasi ke nama string role. |
| [moodle_sync.go:33,36](../../services/auth/internal/domain/moodle_sync.go#L33-L36) | `ADMIN`, `PRINCIPAL`, `VICE_PRINCIPAL_CURRICULUM`, `TEACHER`, `HOMEROOM_TEACHER`, `COUNSELOR` | **Terdampak:** Custom role (mis. `COORDINATOR_CBT`) tidak akan terpetakan ke role Moodle (`editingteacher`/`manager`) meski punya izin `curriculum.manage`. |
| [finance_bku_handler.go:106](../../services/ops/internal/delivery/http/finance_bku_handler.go#L106) | `TREASURER`, `PRINCIPAL` | **Terdampak:** Custom role yang diberi izin `finance.read` tetap hanya melihat pengajuan miliknya sendiri di `GET /api/v1/finance/disbursements`. |
| [ops.go:215,223,225,228,234,242,244-245,252-253](../../services/ops/internal/domain/ops.go#L215-L253) | `PRINCIPAL`, `VICE_PRINCIPAL_CURRICULUM`, `HOMEROOM_TEACHER`, `PARENT`, `ADMIN_STAFF`, `TREASURER` | **Terdampak pada `CanReadFile`:** Custom role dengan izin `letters.manage`, `curriculum.manage`, `finance.read`, atau `reports.view` harus tetap mengandalkan cabang permission; cabang `PRINCIPAL`/`HOMEROOM_TEACHER`/`PARENT` perlu diganti ke permission (`files.read_all`, `class.read`, `children.read`). |

**Catatan Kritis:** Seluruh hardcoded check di atas sebaiknya diganti secara bertahap menjadi pengecekan permission (contoh: `finance.read` untuk melihat semua pengajuan dana, `counseling.read`/`counseling.write` untuk akses BK).

---

## 3. Evaluasi Kesiapan Database-Driven RBAC

### 3.1 Kondisi Skema Saat Ini ([000001_identity_rbac.up.sql](../../migrations/000001_identity_rbac.up.sql))
- **Sudah ada:**
  - `roles` (`id`, `code UNIQUE`, `name`, `description`, `created_at`) — berisi **15 role resmi** dari [seed_roles.sql](../../migrations/seed_roles.sql) (termasuk `TREASURER`).
  - `user_roles` (`id`, `user_id`, `role_id`, `scope_class_id`, `assigned_at`) — mendukung multi-role per user dengan scope kelas opsional.
- **Belum ada (penghambat Role Management dinamis dari frontend):**
  - Tabel **`permissions`** (`id`, `code UNIQUE`, `module`, `label`, `description`, `is_sensitive`, `created_at`).
  - Tabel **`role_permissions`** (`role_id FK`, `permission_id FK`, `PRIMARY KEY (role_id, permission_id)`).
  - Kolom **`is_system BOOLEAN NOT NULL DEFAULT FALSE`** pada tabel `roles`.
  - Kolom **`updated_at`** + trigger `set_updated_at()` pada tabel `roles`.
  - Endpoint CRUD dinamis `/api/v1/admin/roles` (`POST`, `PATCH /:id`, `DELETE /:id`, `PUT /:id/permissions`) dan `GET /api/v1/admin/permissions`.

### 3.2 Role Sistem yang Wajib Dilindungi (`is_system = true`)
Role berikut terikat langsung ke alur bisnis inti, SSO Moodle, atau isolasi privasi sehingga **tidak boleh dihapus atau diubah `code`-nya** melalui UI frontend:
- **`ADMIN`** — Pemilik akses sistem penuh (`*`).
- **`COUNSELOR`** — Penjaga isolasi privasi data BK (`counseling_logs`).
- **`STUDENT`** — Dipakai oleh scoped query portal siswa (`student_profiles.user_id = p.ID`).
- **`PARENT`** — Dipakai oleh scoped query portal orang tua (`parent_student_links`).
- **`TEACHER`** — Terikat pada jadwal mengajar, jurnal, presensi, dan guru piket.
- **`HOMEROOM_TEACHER`** — Terikat pada `scope_class_id` wali kelas.
- **`PRINCIPAL`** — Persetujuan eksekutif & supervisi/PKKS.

### 3.3 Aturan Isolasi Khusus yang Harus Dipertahankan
- **Isolasi BK (`counseling_logs`):** `CanAccessCounseling` **tidak boleh** mengizinkan bypass oleh wildcard `*`. Hanya role/permission eksplisit `counseling.read` / `counseling.write` yang berhak membaca/menulis catatan konseling privat.
- **Invalidasi Sesi Saat Permission Role Berubah:** Karena JWT menyimpan klaim `permissions`, perubahan `role_permissions` di DB harus memicu refresh/re-login (atau `PrincipalLoader` memuat permission ter-cache dari Redis per `user_id` dengan TTL singkat / invalidasi saat `PUT /api/v1/admin/roles/:id/permissions`).

---

## 4. Rancangan Matriks Role Management untuk Frontend

Dikelompokkan per modul agar mudah dirender sebagai **checkbox matrix** di halaman Admin Role Management (`smpn29-portal-web`):

| Grup / Modul | Permission (Standar `resource.action`) | Deskripsi Singkat | Sensitif? |
|---|---|---|---|
| **Admin** | `admin.manage` | Kelola pengguna, role, relasi ortu-siswa, audit log, & retry DLQ | Ya |
| **Admin** | `admin.monitor` | Lihat live traffic monitor log upstream Nginx/Moodle | Ya |
| **Executive** | `executive.view` | Lihat KPI sekolah, EWS, dan supervisi | — |
| **Executive** | `approvals.manage` | Setujui/tolak pengajuan pimpinan, disposisi surat, & pencairan dana | Ya |
| **Curriculum** | `curriculum.manage` | Kelola tahun ajaran, kelas, mapel, kalender, SK mengajar, & e-Rapor | — |
| **Curriculum** | `schedules.manage` | Kelola jadwal pelajaran, jadwal ujian, & jadwal guru piket | — |
| **Curriculum** | `schedules.read` | Lihat jadwal pelajaran/mengajar | — |
| **Curriculum** | `class.all` | Akses lintas seluruh rombel tanpa dibatasi `scope_class_id` | — |
| **Student Affairs** | `students.manage` | Kelola data induk siswa, mutasi, PPDB/MPLS, prestasi, & kegiatan | — |
| **Student Affairs** | `discipline.manage` | Kelola poin kedisiplinan, watchlist, SP1–SP3, & panggilan ortu | — |
| **Student Affairs** | `extracurriculars.manage` | Kelola ekskul, anggota, presensi latihan, & nilai predikat | — |
| **Counseling (BK)** | `counseling.read` | Baca log konseling privat BK *(tanpa bypass `*`)* | **Sangat Sensitif** |
| **Counseling (BK)** | `counseling.write` | Catat & perbarui log konseling privat BK *(tanpa bypass `*`)* | **Sangat Sensitif** |
| **Teacher** | `journals.write` | Isi jurnal mengajar harian | — |
| **Teacher** | `attendance.write` | Catat/ubah presensi siswa | — |
| **Teacher** | `documents.write` | Unggah & revisi perangkat ajar | — |
| **Homeroom** | `class.read` | Lihat data siswa & izin terbatas pada `scope_class_id` | — |
| **Student** | `profile.read` | Lihat profil & data akademik pribadi | — |
| **Student** | `attendance.read` | Lihat riwayat presensi pribadi/anak | — |
| **Student** | `reports.read` | Unduh e-Rapor terpublikasi pribadi/anak | — |
| **Parent** | `children.read` | Lihat data anak yang tertaut di `parent_student_links` | — |
| **Administration (TU)** | `staff.manage` | Kelola data induk GTK/SDM | — |
| **Administration (TU)** | `letters.manage` | Kelola surat masuk/keluar, E-Persuratan QR, & disposisi | — |
| **Facilities (Sarpras)** | `facilities.manage` | Kelola master ruangan/lab, log lab, & tindak lanjut tiket | — |
| **Facilities (Sarpras)** | `assets.manage` | Kelola inventaris aset sekolah & lab CBT | — |
| **Facilities (Sarpras)** | `bookings.manage` | Setujui/tolak peminjaman ruang | — |
| **Library** | `library.manage` | Kelola katalog buku & sirkulasi peminjaman | — |
| **CMS / Humas** | `cms.manage` | Kelola artikel, hero banner, pengumuman, & halaman publik | — |
| **CMS / Humas** | `feedbacks.manage` | Tindak lanjuti pengaduan/saran masyarakat | — |
| **CMS / Humas** | `alumni.manage` | Kelola & verifikasi data alumni | — |
| **Finance** | `finance.read` | Lihat dashboard serapan, RKAS, BKU, & laporan realisasi | — |
| **Finance** | `finance.manage` | Kelola RKAS, transaksi BKU, pencairan dana, & verifikasi SPJ | Ya |
| **System / Reports** | `dashboard.view` | Akses dasar dashboard portal setelah login | — |
| **System / Reports** | `reports.view` | Lihat & ekspor laporan lintas modul | — |

---

## 5. Urutan Langkah Implementasi yang Direkomendasikan
1. Buat migrasi `permissions`, `role_permissions`, serta kolom `roles.is_system` & `roles.updated_at`, lalu seed seluruh permission baku di atas.
2. Normalkan `admin:manage` → `admin.manage` dan `admin:monitor` → `admin.monitor` di `auth`, `worker`, `openapi.go`, dan frontend (dengan fallback sementara saat membaca JWT lama).
3. Tambahkan CRUD role dinamis di `services/auth` (`/api/v1/admin/permissions`, `POST/PATCH/DELETE /api/v1/admin/roles`, `PUT /api/v1/admin/roles/:id/permissions`) dengan proteksi `409 SYSTEM_ROLE_LOCKED` untuk role `is_system = true`.
4. Ganti seluruh hardcoded role checks di `finance_bku_handler.go`, `ops.go`, dan `moodle_sync.go` agar berbasis permission murni.
