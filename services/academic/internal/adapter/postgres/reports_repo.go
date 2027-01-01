package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ExamGradeRow adalah satu baris nilai ujian untuk bulk import atau ekspor laporan.
type ExamGradeRow struct {
	StudentProfileID string  `json:"studentProfileId"`
	StudentName      string  `json:"studentName,omitempty"`
	NIS              string  `json:"nis,omitempty"`
	SubjectID        string  `json:"subjectId"`
	SubjectName      string  `json:"subjectName,omitempty"`
	ClassID          string  `json:"classId"`
	ClassName        string  `json:"className,omitempty"`
	AcademicYear     string  `json:"academicYear"`
	Semester         int     `json:"semester"`
	ExamType         string  `json:"examType"` // PTS, UTS, PAS, PAT, UAS, TUGAS
	Score            float64 `json:"score"`
	Notes            *string `json:"notes,omitempty"`
}

// AttendanceReportRow merangkum kehadiran satu siswa pada periode bulanan atau semester.
type AttendanceReportRow struct {
	StudentProfileID string `json:"studentProfileId"`
	NIS              string `json:"nis"`
	StudentName      string `json:"studentName"`
	ClassName        string `json:"className"`
	Present          int64  `json:"present"`
	Late             int64  `json:"late"`
	Sick             int64  `json:"sick"`
	Permission       int64  `json:"permission"`
	Absent           int64  `json:"absent"`
}

// BulkUpsertExamGrades memasukkan nilai ujian secara massal menggunakan pgx.Batch idempoten.
func (r *Repository) BulkUpsertExamGrades(ctx context.Context, recordedBy string, rows []ExamGradeRow) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	qCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	batch := &pgx.Batch{}
	for _, g := range rows {
		batch.Queue(`
			INSERT INTO exam_grades (
				student_profile_id, subject_id, class_id, academic_year, semester, exam_type, score, notes, recorded_by
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, NULLIF($9, '')::uuid)
			ON CONFLICT (student_profile_id, subject_id, academic_year, semester, exam_type) DO UPDATE SET
				score       = EXCLUDED.score,
				notes       = COALESCE(EXCLUDED.notes, exam_grades.notes),
				recorded_by = EXCLUDED.recorded_by,
				updated_at  = NOW()
		`, g.StudentProfileID, g.SubjectID, g.ClassID, g.AcademicYear, g.Semester, g.ExamType, g.Score, g.Notes, recordedBy)
	}

	br := r.pool.SendBatch(qCtx, batch)
	defer func() {
		_ = br.Close()
	}()

	inserted := 0
	for range rows {
		if _, err := br.Exec(); err != nil {
			return inserted, fmt.Errorf("gagal eksekusi batch nilai ujian: %w", err)
		}
		inserted++
	}
	return inserted, nil
}

// GetMonthlyAttendanceReport menyusun rekap presensi bulanan per siswa.
func (r *Repository) GetMonthlyAttendanceReport(ctx context.Context, year, month int, classID string) ([]AttendanceReportRow, error) {
	qCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	startDate := fmt.Sprintf("%04d-%02d-01", year, month)
	rows, err := r.pool.Query(qCtx, `
		SELECT
			sp.id::text,
			sp.nis,
			u.full_name,
			COALESCE(c.name, ''),
			COUNT(a.id) FILTER (WHERE a.status = 'PRESENT'),
			COUNT(a.id) FILTER (WHERE a.status = 'LATE'),
			COUNT(a.id) FILTER (WHERE a.status = 'SICK'),
			COUNT(a.id) FILTER (WHERE a.status = 'PERMISSION'),
			COUNT(a.id) FILTER (WHERE a.status = 'ABSENT')
		FROM student_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		LEFT JOIN classes c ON c.id = sp.current_class_id
		LEFT JOIN attendances a ON a.student_profile_id = sp.id
			AND a.date >= $1::date
			AND a.date < ($1::date + INTERVAL '1 month')
		WHERE sp.status = 'ACTIVE'
		  AND ($2 = '' OR sp.current_class_id = $2::uuid)
		GROUP BY sp.id, sp.nis, u.full_name, c.name
		ORDER BY c.name ASC, u.full_name ASC
	`, startDate, classID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat laporan presensi bulanan: %w", err)
	}
	defer rows.Close()

	return scanAttendanceReport(rows)
}

// GetSemesterAttendanceReport menyusun rekap presensi semester berdasarkan rentang bulan standar Indonesia
// (Semester 1: Juli–Desember tahun awal, Semester 2: Januari–Juni tahun akhir).
func (r *Repository) GetSemesterAttendanceReport(ctx context.Context, startDate, endDate, classID string) ([]AttendanceReportRow, error) {
	qCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT
			sp.id::text,
			sp.nis,
			u.full_name,
			COALESCE(c.name, ''),
			COUNT(a.id) FILTER (WHERE a.status = 'PRESENT'),
			COUNT(a.id) FILTER (WHERE a.status = 'LATE'),
			COUNT(a.id) FILTER (WHERE a.status = 'SICK'),
			COUNT(a.id) FILTER (WHERE a.status = 'PERMISSION'),
			COUNT(a.id) FILTER (WHERE a.status = 'ABSENT')
		FROM student_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		LEFT JOIN classes c ON c.id = sp.current_class_id
		LEFT JOIN attendances a ON a.student_profile_id = sp.id
			AND a.date >= $1::date
			AND a.date <= $2::date
		WHERE sp.status = 'ACTIVE'
		  AND ($3 = '' OR sp.current_class_id = $3::uuid)
		GROUP BY sp.id, sp.nis, u.full_name, c.name
		ORDER BY c.name ASC, u.full_name ASC
	`, startDate, endDate, classID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat laporan presensi semester: %w", err)
	}
	defer rows.Close()

	return scanAttendanceReport(rows)
}

// GetExamGradesReport menyusun laporan nilai ujian tengah semester (PTS/UTS) maupun semester (PAS/PAT/UAS).
func (r *Repository) GetExamGradesReport(ctx context.Context, academicYear string, semester int, examType, classID string) ([]ExamGradeRow, error) {
	qCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT
			eg.student_profile_id::text,
			u.full_name,
			sp.nis,
			eg.subject_id::text,
			s.name,
			eg.class_id::text,
			c.name,
			eg.academic_year,
			eg.semester,
			eg.exam_type,
			eg.score,
			eg.notes
		FROM exam_grades eg
		INNER JOIN student_profiles sp ON sp.id = eg.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		INNER JOIN subjects s ON s.id = eg.subject_id
		INNER JOIN classes c ON c.id = eg.class_id
		WHERE ($1 = '' OR eg.academic_year = $1)
		  AND ($2 = 0 OR eg.semester = $2)
		  AND ($3 = '' OR eg.exam_type = $3)
		  AND ($4 = '' OR eg.class_id = $4::uuid)
		ORDER BY c.name ASC, u.full_name ASC, s.name ASC
	`, academicYear, semester, examType, classID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat laporan nilai ujian: %w", err)
	}
	defer rows.Close()

	out := make([]ExamGradeRow, 0)
	for rows.Next() {
		var g ExamGradeRow
		if err := rows.Scan(
			&g.StudentProfileID, &g.StudentName, &g.NIS,
			&g.SubjectID, &g.SubjectName,
			&g.ClassID, &g.ClassName,
			&g.AcademicYear, &g.Semester, &g.ExamType, &g.Score, &g.Notes,
		); err != nil {
			return nil, fmt.Errorf("gagal membaca baris nilai ujian: %w", err)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func scanAttendanceReport(rows pgx.Rows) ([]AttendanceReportRow, error) {
	out := make([]AttendanceReportRow, 0)
	for rows.Next() {
		var row AttendanceReportRow
		if err := rows.Scan(
			&row.StudentProfileID, &row.NIS, &row.StudentName, &row.ClassName,
			&row.Present, &row.Late, &row.Sick, &row.Permission, &row.Absent,
		); err != nil {
			return nil, fmt.Errorf("gagal membaca baris laporan presensi: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
