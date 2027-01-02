package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// AttendanceEntry merepresentasikan satu baris riwayat presensi siswa.
type AttendanceEntry struct {
	Date   string  `json:"date"`
	Status string  `json:"status"`
	Source string  `json:"source"`
	Notes  *string `json:"notes,omitempty"`
}

// GetChildProfile memuat data induk anak beserta info kontak Wali Kelas.
func (r *Repository) GetChildProfile(ctx context.Context, studentProfileID string) (domain.ChildProfile, error) {
	if r.pool == nil {
		return domain.ChildProfile{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var cp domain.ChildProfile
	err := r.pool.QueryRow(qCtx, `
		SELECT sp.id::text, sp.nis, sp.nisn, u.full_name,
		       c.id::text, c.name, c.academic_year,
		       ht.full_name, ht.email
		FROM student_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		LEFT JOIN classes c ON c.id = sp.current_class_id
		LEFT JOIN users ht ON ht.id = c.homeroom_teacher_id
		WHERE sp.id = $1::uuid
	`, studentProfileID).Scan(
		&cp.StudentProfileID, &cp.NIS, &cp.NISN, &cp.FullName,
		&cp.ClassID, &cp.ClassName, &cp.AcademicYear,
		&cp.HomeroomTeacherName, &cp.HomeroomTeacherEmail,
	)
	if err != nil {
		return domain.ChildProfile{}, fmt.Errorf("profil anak tidak ditemukan: %w", err)
	}
	return cp, nil
}

// ListParentLeaveRequests memuat riwayat pengajuan izin yang dibuat oleh akun Orang Tua
// dengan filter opsional studentId dan status.
func (r *Repository) ListParentLeaveRequests(ctx context.Context, parentUserID, studentID, status string) ([]domain.LeaveRequest, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, start_date::text, end_date::text,
		       reason_type, reason_detail, attachment_key, status
		FROM leave_requests
		WHERE requested_by = $1::uuid
		  AND ($2 = '' OR student_profile_id::text = $2)
		  AND ($3 = '' OR status = $3)
		ORDER BY created_at DESC
	`, parentUserID, strings.TrimSpace(studentID), strings.ToUpper(strings.TrimSpace(status)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat riwayat izin orang tua: %w", err)
	}
	defer rows.Close()

	items := make([]domain.LeaveRequest, 0)
	for rows.Next() {
		var lr domain.LeaveRequest
		if scanErr := rows.Scan(&lr.ID, &lr.StudentProfileID, &lr.StartDate, &lr.EndDate, &lr.ReasonType, &lr.ReasonDetail, &lr.AttachmentFileKey, &lr.Status); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai riwayat izin: %w", scanErr)
		}
		items = append(items, lr)
	}
	return items, rows.Err()
}

// ListChildReportCards memuat daftar e-Rapor yang sudah dipublikasikan beserta fileKey & catatan wali kelas.
func (r *Repository) ListChildReportCards(ctx context.Context, studentProfileID string) ([]domain.ReportCardItem, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, academic_year, semester, file_key, homeroom_notes, is_published
		FROM report_cards
		WHERE student_profile_id = $1::uuid AND is_published = TRUE
		ORDER BY academic_year DESC, semester DESC
	`, studentProfileID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat e-Rapor anak: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ReportCardItem, 0)
	for rows.Next() {
		var it domain.ReportCardItem
		if scanErr := rows.Scan(&it.ID, &it.AcademicYear, &it.Semester, &it.FileKey, &it.HomeroomNotes, &it.IsPublished); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai e-Rapor anak: %w", scanErr)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// FindStudentProfileIDByUserID mengambil student_profiles.id milik user login.
func (r *Repository) FindStudentProfileIDByUserID(ctx context.Context, userID string) (string, error) {
	if r.pool == nil {
		return "", errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var id string
	if err := r.pool.QueryRow(qCtx, `SELECT id::text FROM student_profiles WHERE user_id = $1::uuid`, userID).Scan(&id); err != nil {
		return "", fmt.Errorf("profil siswa tidak ditemukan: %w", err)
	}
	return id, nil
}

// ListStudentAttendances memuat riwayat presensi siswa dengan filter opsional month & year.
func (r *Repository) ListStudentAttendances(ctx context.Context, studentProfileID string, year, month int) ([]AttendanceEntry, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT date::text, status, source, notes
		FROM attendances
		WHERE student_profile_id = $1::uuid
		  AND ($2 = 0 OR EXTRACT(YEAR FROM date)::int = $2)
		  AND ($3 = 0 OR EXTRACT(MONTH FROM date)::int = $3)
		ORDER BY date DESC
	`, studentProfileID, year, month)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat riwayat presensi siswa: %w", err)
	}
	defer rows.Close()

	items := make([]AttendanceEntry, 0)
	for rows.Next() {
		var a AttendanceEntry
		if scanErr := rows.Scan(&a.Date, &a.Status, &a.Source, &a.Notes); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai presensi siswa: %w", scanErr)
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

// ListStudentExamGrades memuat rincian nilai ujian (exam_grades) untuk satu siswa.
func (r *Repository) ListStudentExamGrades(ctx context.Context, studentProfileID, academicYear string, semester int, examType string) ([]ExamGradeRow, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT eg.student_profile_id::text, u.full_name, sp.nis,
		       eg.subject_id::text, sub.name, eg.class_id::text, c.name,
		       eg.academic_year, eg.semester, eg.exam_type, eg.score, eg.notes
		FROM exam_grades eg
		INNER JOIN student_profiles sp ON sp.id = eg.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		INNER JOIN subjects sub ON sub.id = eg.subject_id
		INNER JOIN classes c ON c.id = eg.class_id
		WHERE eg.student_profile_id = $1::uuid
		  AND ($2 = '' OR eg.academic_year = $2)
		  AND ($3 = 0 OR eg.semester = $3)
		  AND ($4 = '' OR eg.exam_type = $4)
		ORDER BY eg.academic_year DESC, eg.semester DESC, sub.name ASC, eg.exam_type ASC
	`, studentProfileID, strings.TrimSpace(academicYear), semester, strings.ToUpper(strings.TrimSpace(examType)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat nilai ujian siswa: %w", err)
	}
	defer rows.Close()

	items := make([]ExamGradeRow, 0)
	for rows.Next() {
		var g ExamGradeRow
		if scanErr := rows.Scan(
			&g.StudentProfileID, &g.StudentName, &g.NIS,
			&g.SubjectID, &g.SubjectName, &g.ClassID, &g.ClassName,
			&g.AcademicYear, &g.Semester, &g.ExamType, &g.Score, &g.Notes,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai nilai ujian siswa: %w", scanErr)
		}
		items = append(items, g)
	}
	return items, rows.Err()
}

// GetHomeroomAttendanceSummary merekap presensi rombel per tanggal atau per bulan/tahun.
func (r *Repository) GetHomeroomAttendanceSummary(ctx context.Context, classID, date string, year, month int) (domain.AttendanceSummary, error) {
	if r.pool == nil {
		return domain.AttendanceSummary{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	label := date
	if label == "" && year > 0 && month > 0 {
		label = fmt.Sprintf("%04d-%02d", year, month)
	}
	s := domain.AttendanceSummary{Date: label}

	err := r.pool.QueryRow(qCtx, `
		SELECT
			COUNT(*) FILTER (WHERE a.status = 'PRESENT'),
			COUNT(*) FILTER (WHERE a.status = 'LATE'),
			COUNT(*) FILTER (WHERE a.status = 'SICK'),
			COUNT(*) FILTER (WHERE a.status = 'PERMISSION'),
			COUNT(*) FILTER (WHERE a.status = 'ABSENT')
		FROM attendances a
		INNER JOIN student_profiles sp ON sp.id = a.student_profile_id
		WHERE sp.current_class_id = $1::uuid
		  AND (
		    ($2 <> '' AND a.date = $2::date)
		    OR ($2 = '' AND ($3 = 0 OR EXTRACT(YEAR FROM a.date)::int = $3) AND ($4 = 0 OR EXTRACT(MONTH FROM a.date)::int = $4))
		  )
	`, classID, strings.TrimSpace(date), year, month).Scan(&s.Present, &s.Late, &s.Sick, &s.Permission, &s.Absent)
	if err != nil {
		return domain.AttendanceSummary{}, fmt.Errorf("gagal memuat rekap presensi rombel: %w", err)
	}
	return s, nil
}

// ListHomeroomDisciplinePoints memuat poin kedisiplinan siswa khusus rombel Wali Kelas.
func (r *Repository) ListHomeroomDisciplinePoints(ctx context.Context, classID string) ([]domain.DisciplinePoint, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT dp.id::text, dp.student_profile_id::text, dp.point_type, dp.category, dp.points, dp.description, dp.occurred_on::text
		FROM discipline_points dp
		INNER JOIN student_profiles sp ON sp.id = dp.student_profile_id
		WHERE sp.current_class_id = $1::uuid
		ORDER BY dp.occurred_on DESC, dp.created_at DESC
	`, classID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat poin kedisiplinan rombel: %w", err)
	}
	defer rows.Close()

	items := make([]domain.DisciplinePoint, 0)
	for rows.Next() {
		var dp domain.DisciplinePoint
		if scanErr := rows.Scan(&dp.ID, &dp.StudentProfileID, &dp.PointType, &dp.Category, &dp.Points, &dp.Description, &dp.OccurredOn); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai poin kedisiplinan rombel: %w", scanErr)
		}
		items = append(items, dp)
	}
	return items, rows.Err()
}

// UpdateHomeroomReportCardNotes menyimpan catatan wali kelas pada e-Rapor siswa di rombelnya.
func (r *Repository) UpdateHomeroomReportCardNotes(ctx context.Context, reportCardID, classID, notes string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE report_cards
		SET homeroom_notes = $1, updated_at = NOW()
		WHERE id = $2::uuid AND class_id = $3::uuid
	`, strings.TrimSpace(notes), reportCardID, classID)
	if err != nil {
		return fmt.Errorf("gagal menyimpan catatan wali kelas: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New("e-Rapor tidak ditemukan pada rombel ini")
	}
	return nil
}
