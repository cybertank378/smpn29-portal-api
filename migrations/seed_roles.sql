-- seed_roles.sql
-- Seeder idempoten untuk 15 role resmi SMPN 29 Jakarta

INSERT INTO roles (code, name, description)
VALUES
    ('PRINCIPAL', 'Kepala Sekolah', 'Akses eksekutif KPI sekolah, approval center, EWS, supervisi, dan PKKS.'),
    ('VICE_PRINCIPAL_CURRICULUM', 'Wakasek Kurikulum', 'Pengelolaan jadwal, perangkat ajar, monitoring CBT, dan e-Rapor.'),
    ('VICE_PRINCIPAL_STUDENT_AFFAIRS', 'Wakasek Kesiswaan', 'Pengelolaan poin kedisiplinan, ekstrakurikuler, prestasi, dan PPDB/MPLS.'),
    ('VICE_PRINCIPAL_FACILITIES', 'Wakasek Sarpras', 'Pengelolaan aset, laboratorium CBT, tiket kerusakan, dan booking ruang.'),
    ('VICE_PRINCIPAL_PR', 'Wakasek Humas', 'Pengelolaan konten publik CMS, pengumuman, alumni, dan pengaduan masyarakat.'),
    ('TEACHER', 'Guru', 'Akses jadwal mengajar, jurnal pelajaran, presensi kelas, dan perangkat ajar.'),
    ('HOMEROOM_TEACHER', 'Wali Kelas', 'Akses pembinaan siswa, rekap presensi, dan e-Rapor terbatas pada scope kelas.'),
    ('COUNSELOR', 'Guru BK', 'Akses terisolasi log bimbingan konseling dan rujukan siswa berisiko.'),
    ('ADMIN_STAFF', 'Tata Usaha', 'Pengelolaan SIS, persuratan otomatis ber-QR, dan administrasi GTK.'),
    ('TREASURER', 'Bendahara Keuangan', 'Pengelolaan RKAS, Buku Kas Umum (BKU), SPJ, dan pencairan pengajuan dana.'),
    ('LIBRARIAN', 'Pustakawan', 'Pengelolaan katalog buku dan sirkulasi peminjaman perpustakaan.'),
    ('LAB_STAFF', 'Staf Laboratorium', 'Pengelolaan inventaris dan pemeliharaan perangkat lab/CBT.'),
    ('STUDENT', 'Siswa', 'Akses profil pribadi, jadwal, presensi, tugas/LMS, dan e-Rapor pribadi.'),
    ('PARENT', 'Orang Tua/Wali', 'Akses pemantauan presensi, poin kedisiplinan, dan e-Rapor anak tertaut.'),
    ('ADMIN', 'Administrator Sistem', 'Akses administrasi penuh sistem portal dan manajemen role pengguna.')
ON CONFLICT (code) DO UPDATE
SET
    name = EXCLUDED.name,
    description = EXCLUDED.description;
