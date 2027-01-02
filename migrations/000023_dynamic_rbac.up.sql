-- 000023_dynamic_rbac.up.sql
-- Database-Driven RBAC: perluasan tabel roles, pembuatan permissions & role_permissions,
-- serta seed awal seluruh permission baku (resource.action) sesuai docs/dev/RBAC_AUDIT.md.

ALTER TABLE roles
    ADD COLUMN IF NOT EXISTS is_system  BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

DROP TRIGGER IF EXISTS trg_roles_updated_at ON roles;
CREATE TRIGGER trg_roles_updated_at
    BEFORE UPDATE ON roles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

UPDATE roles
SET is_system = TRUE
WHERE code IN (
    'ADMIN', 'PRINCIPAL', 'TREASURER',
    'VICE_PRINCIPAL_CURRICULUM', 'VICE_PRINCIPAL_STUDENT_AFFAIRS',
    'VICE_PRINCIPAL_FACILITIES', 'VICE_PRINCIPAL_PR',
    'TEACHER', 'HOMEROOM_TEACHER', 'COUNSELOR',
    'ADMIN_STAFF', 'LIBRARIAN', 'LAB_STAFF',
    'STUDENT', 'PARENT'
);

CREATE TABLE IF NOT EXISTS permissions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(100) NOT NULL UNIQUE,
    module      VARCHAR(64) NOT NULL,
    name        VARCHAR(120) NOT NULL,
    description TEXT,
    is_sensitive BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_permissions_module ON permissions (module, code);

CREATE TABLE IF NOT EXISTS role_permissions (
    role_id       UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

-- Seed seluruh permission resmi (standar resource.action)
INSERT INTO permissions (code, module, name, description, is_sensitive)
VALUES
    ('*', 'System', 'Wildcard Akses Penuh', 'Akses penuh seluruh modul kecuali isolasi BK.', TRUE),
    ('dashboard.view', 'System', 'Lihat Dashboard', 'Akses dasar dashboard portal setelah login.', FALSE),
    ('reports.view', 'System', 'Lihat & Ekspor Laporan', 'Lihat dan ekspor laporan lintas modul.', FALSE),
    ('admin.manage', 'Admin', 'Kelola Admin & RBAC', 'Kelola pengguna, role, relasi ortu-siswa, audit log, dan retry DLQ.', TRUE),
    ('admin.monitor', 'Admin', 'Monitor Traffic Live', 'Lihat live traffic monitor log upstream Nginx/Moodle.', TRUE),
    ('executive.view', 'Executive', 'Dashboard Eksekutif', 'Lihat KPI sekolah, EWS, dan supervisi.', FALSE),
    ('approvals.manage', 'Executive', 'Persetujuan Pimpinan', 'Setujui/tolak pengajuan pimpinan, disposisi surat, dan pencairan dana.', TRUE),
    ('curriculum.manage', 'Curriculum', 'Kelola Kurikulum', 'Kelola tahun ajaran, kelas, mapel, kalender, SK mengajar, dan e-Rapor.', FALSE),
    ('schedules.manage', 'Curriculum', 'Kelola Jadwal', 'Kelola jadwal pelajaran, jadwal ujian, dan jadwal guru piket.', FALSE),
    ('schedules.read', 'Curriculum', 'Lihat Jadwal', 'Lihat jadwal pelajaran dan jadwal mengajar.', FALSE),
    ('class.all', 'Curriculum', 'Akses Semua Kelas', 'Akses lintas seluruh rombel tanpa dibatasi scope_class_id.', FALSE),
    ('students.manage', 'Student Affairs', 'Kelola Kesiswaan & Induk', 'Kelola data induk siswa, mutasi, PPDB/MPLS, prestasi, dan kegiatan.', FALSE),
    ('discipline.manage', 'Student Affairs', 'Kelola Kedisiplinan', 'Kelola poin pelanggaran/apresiasi, watchlist, SP1-SP3, dan panggilan ortu.', FALSE),
    ('extracurriculars.manage', 'Student Affairs', 'Kelola Ekstrakurikuler', 'Kelola ekskul, anggota, presensi latihan, dan nilai predikat.', FALSE),
    ('counseling.read', 'Counseling', 'Baca Log BK', 'Baca log konseling privat BK (tanpa bypass wildcard *).', TRUE),
    ('counseling.write', 'Counseling', 'Tulis Log BK', 'Catat dan perbarui log konseling privat BK (tanpa bypass wildcard *).', TRUE),
    ('journals.write', 'Teacher', 'Isi Jurnal Mengajar', 'Catat jurnal mengajar harian.', FALSE),
    ('attendance.write', 'Teacher', 'Catat Presensi', 'Catat atau ubah presensi siswa.', FALSE),
    ('documents.write', 'Teacher', 'Kelola Perangkat Ajar', 'Unggah dan revisi perangkat ajar.', FALSE),
    ('class.read', 'Homeroom', 'Baca Rombel Wali Kelas', 'Lihat data siswa dan izin terbatas pada scope_class_id.', FALSE),
    ('profile.read', 'Student', 'Baca Profil Pribadi', 'Lihat profil dan data akademik pribadi siswa.', FALSE),
    ('attendance.read', 'Student', 'Baca Presensi', 'Lihat riwayat presensi pribadi/anak.', FALSE),
    ('reports.read', 'Student', 'Baca e-Rapor', 'Unduh e-Rapor terpublikasi pribadi/anak.', FALSE),
    ('children.read', 'Parent', 'Baca Data Anak', 'Lihat data anak yang tertaut di parent_student_links.', FALSE),
    ('staff.manage', 'Administration', 'Kelola GTK/SDM', 'Kelola data induk GTK/SDM.', FALSE),
    ('letters.manage', 'Administration', 'Kelola Persuratan', 'Kelola surat masuk/keluar, QR, dan disposisi.', FALSE),
    ('facilities.manage', 'Facilities', 'Kelola Sarpras & Ruang', 'Kelola master ruangan/lab, log lab, dan tiket fasilitas.', FALSE),
    ('assets.manage', 'Facilities', 'Kelola Aset', 'Kelola inventaris aset sekolah dan lab CBT.', FALSE),
    ('bookings.manage', 'Facilities', 'Kelola Booking Ruang', 'Setujui atau tolak peminjaman ruang.', FALSE),
    ('library.manage', 'Library', 'Kelola Perpustakaan', 'Kelola katalog buku dan sirkulasi peminjaman.', FALSE),
    ('cms.manage', 'CMS', 'Kelola Konten CMS', 'Kelola artikel, banner, dan pengumuman publik.', FALSE),
    ('feedbacks.manage', 'CMS', 'Kelola Pengaduan', 'Tindak lanjuti saran dan pengaduan masyarakat.', FALSE),
    ('alumni.manage', 'CMS', 'Kelola Alumni', 'Kelola dan verifikasi data alumni.', FALSE),
    ('finance.read', 'Finance', 'Baca Keuangan', 'Lihat dashboard serapan, RKAS, BKU, dan laporan realisasi.', FALSE),
    ('finance.manage', 'Finance', 'Kelola Keuangan', 'Kelola RKAS, BKU, pencairan dana, dan verifikasi SPJ.', TRUE)
ON CONFLICT (code) DO UPDATE
SET
    module       = EXCLUDED.module,
    name         = EXCLUDED.name,
    description  = EXCLUDED.description,
    is_sensitive = EXCLUDED.is_sensitive;

-- Seed relasi role_permissions awal untuk 15 role sistem
WITH mapping (role_code, perm_code) AS (
    VALUES
        ('ADMIN', '*'),
        ('PRINCIPAL', 'dashboard.view'), ('PRINCIPAL', 'executive.view'), ('PRINCIPAL', 'approvals.manage'),
        ('PRINCIPAL', 'class.all'), ('PRINCIPAL', 'reports.view'), ('PRINCIPAL', 'counseling.read'), ('PRINCIPAL', 'finance.read'),
        ('TREASURER', 'dashboard.view'), ('TREASURER', 'finance.manage'), ('TREASURER', 'finance.read'), ('TREASURER', 'reports.view'),
        ('VICE_PRINCIPAL_CURRICULUM', 'dashboard.view'), ('VICE_PRINCIPAL_CURRICULUM', 'curriculum.manage'),
        ('VICE_PRINCIPAL_CURRICULUM', 'schedules.manage'), ('VICE_PRINCIPAL_CURRICULUM', 'class.all'), ('VICE_PRINCIPAL_CURRICULUM', 'reports.view'),
        ('VICE_PRINCIPAL_STUDENT_AFFAIRS', 'dashboard.view'), ('VICE_PRINCIPAL_STUDENT_AFFAIRS', 'students.manage'),
        ('VICE_PRINCIPAL_STUDENT_AFFAIRS', 'discipline.manage'), ('VICE_PRINCIPAL_STUDENT_AFFAIRS', 'extracurriculars.manage'),
        ('VICE_PRINCIPAL_STUDENT_AFFAIRS', 'class.all'),
        ('VICE_PRINCIPAL_FACILITIES', 'dashboard.view'), ('VICE_PRINCIPAL_FACILITIES', 'facilities.manage'),
        ('VICE_PRINCIPAL_FACILITIES', 'assets.manage'), ('VICE_PRINCIPAL_FACILITIES', 'bookings.manage'),
        ('VICE_PRINCIPAL_PR', 'dashboard.view'), ('VICE_PRINCIPAL_PR', 'cms.manage'),
        ('VICE_PRINCIPAL_PR', 'feedbacks.manage'), ('VICE_PRINCIPAL_PR', 'alumni.manage'),
        ('TEACHER', 'dashboard.view'), ('TEACHER', 'schedules.read'), ('TEACHER', 'journals.write'),
        ('TEACHER', 'attendance.write'), ('TEACHER', 'documents.write'),
        ('HOMEROOM_TEACHER', 'dashboard.view'), ('HOMEROOM_TEACHER', 'schedules.read'),
        ('HOMEROOM_TEACHER', 'attendance.write'), ('HOMEROOM_TEACHER', 'class.read'), ('HOMEROOM_TEACHER', 'reports.view'),
        ('COUNSELOR', 'dashboard.view'), ('COUNSELOR', 'counseling.read'), ('COUNSELOR', 'counseling.write'), ('COUNSELOR', 'class.all'),
        ('ADMIN_STAFF', 'dashboard.view'), ('ADMIN_STAFF', 'students.manage'), ('ADMIN_STAFF', 'staff.manage'),
        ('ADMIN_STAFF', 'letters.manage'), ('ADMIN_STAFF', 'class.all'),
        ('LIBRARIAN', 'dashboard.view'), ('LIBRARIAN', 'library.manage'),
        ('LAB_STAFF', 'dashboard.view'), ('LAB_STAFF', 'assets.manage'), ('LAB_STAFF', 'facilities.manage'),
        ('STUDENT', 'dashboard.view'), ('STUDENT', 'profile.read'), ('STUDENT', 'schedules.read'),
        ('STUDENT', 'attendance.read'), ('STUDENT', 'reports.read'),
        ('PARENT', 'dashboard.view'), ('PARENT', 'children.read'), ('PARENT', 'attendance.read'), ('PARENT', 'reports.read')
)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM mapping m
JOIN roles r ON r.code = m.role_code
JOIN permissions p ON p.code = m.perm_code
ON CONFLICT DO NOTHING;
