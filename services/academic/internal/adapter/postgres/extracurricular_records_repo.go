package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ExtracurricularAttendance merepresentasikan presensi satu anggota ekskul pada satu sesi latihan.
type ExtracurricularAttendance struct {
	ID                string  `json:"id"`
	ExtracurricularID string  `json:"extracurricularId"`
	StudentProfileID  string  `json:"studentProfileId"`
	StudentName       *string `json:"studentName,omitempty"`
	SessionDate       string  `json:"sessionDate"`
	Status            string  `json:"status"`
	Notes             *string `json:"notes,omitempty"`
}

// ExtracurricularGrade merepresentasikan nilai predikat (A/B/C/D) & deskripsi capaian ekskul untuk e-Rapor.
type ExtracurricularGrade struct {
	ID                string  `json:"id"`
	ExtracurricularID string  `json:"extracurricularId"`
	StudentProfileID  string  `json:"studentProfileId"`
	StudentName       *string `json:"studentName,omitempty"`
	AcademicYear      string  `json:"academicYear"`
	Semester          int     `json:"semester"`
	Predicate         string  `json:"predicate"`
	Description       string  `json:"description"`
}

// ListExtracurricularAttendances memuat daftar presensi kegiatan ekskul dengan filter tanggal atau bulan/tahun.
func (r *Repository) ListExtracurricularAttendances(ctx context.Context, extraID, date string, year, month int) ([]ExtracurricularAttendance, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT ea.id::text, ea.extracurricular_id::text, ea.student_profile_id::text, u.full_name,
		       ea.session_date::text, ea.status, ea.notes
		FROM extracurricular_attendances ea
		INNER JOIN student_profiles sp ON sp.id = ea.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		WHERE ea.extracurricular_id = $1::uuid
		  AND (
		    ($2 <> '' AND ea.session_date = $2::date)
		    OR ($2 = '' AND ($3 = 0 OR EXTRACT(YEAR FROM ea.session_date)::int = $3) AND ($4 = 0 OR EXTRACT(MONTH FROM ea.session_date)::int = $4))
		  )
		ORDER BY ea.session_date DESC, u.full_name ASC
	`, extraID, strings.TrimSpace(date), year, month)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat presensi ekstrakurikuler: %w", err)
	}
	defer rows.Close()

	items := make([]ExtracurricularAttendance, 0)
	for rows.Next() {
		var a ExtracurricularAttendance
		if scanErr := rows.Scan(&a.ID, &a.ExtracurricularID, &a.StudentProfileID, &a.StudentName,
			&a.SessionDate, &a.Status, &a.Notes); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai presensi ekstrakurikuler: %w", scanErr)
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

// UpsertExtracurricularAttendancesBatch menyimpan/memperbarui presensi satu sesi latihan ekskul sekaligus.
func (r *Repository) UpsertExtracurricularAttendancesBatch(ctx context.Context, extraID, sessionDate, recordedBy string, items []ExtracurricularAttendance) (int, error) {
	if r.pool == nil {
		return 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return 0, fmt.Errorf("gagal memulai transaksi presensi ekskul: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO extracurricular_attendances (extracurricular_id, student_profile_id, session_date, status, notes, recorded_by)
			VALUES ($1::uuid, $2::uuid, $3::date, $4, $5, $6::uuid)
			ON CONFLICT (extracurricular_id, student_profile_id, session_date) DO UPDATE SET
				status = EXCLUDED.status,
				notes = EXCLUDED.notes,
				recorded_by = EXCLUDED.recorded_by
		`, extraID, it.StudentProfileID, sessionDate, it.Status, it.Notes, recordedBy)
	}
	res := tx.SendBatch(qCtx, batch)
	for range items {
		if _, execErr := res.Exec(); execErr != nil {
			_ = res.Close()
			return 0, fmt.Errorf("gagal menyimpan presensi ekskul: %w", execErr)
		}
	}
	if err := res.Close(); err != nil {
		return 0, fmt.Errorf("gagal menutup batch presensi ekskul: %w", err)
	}
	if err := tx.Commit(qCtx); err != nil {
		return 0, fmt.Errorf("gagal commit presensi ekskul: %w", err)
	}
	return len(items), nil
}

// ListExtracurricularGrades memuat daftar nilai predikat anggota ekskul.
func (r *Repository) ListExtracurricularGrades(ctx context.Context, extraID, academicYear string, semester int) ([]ExtracurricularGrade, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT eg.id::text, eg.extracurricular_id::text, eg.student_profile_id::text, u.full_name,
		       eg.academic_year, eg.semester, eg.predicate, eg.description
		FROM extracurricular_grades eg
		INNER JOIN student_profiles sp ON sp.id = eg.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		WHERE eg.extracurricular_id = $1::uuid
		  AND ($2 = '' OR eg.academic_year = $2)
		  AND ($3 = 0 OR eg.semester = $3)
		ORDER BY eg.academic_year DESC, eg.semester DESC, u.full_name ASC
	`, extraID, strings.TrimSpace(academicYear), semester)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat nilai predikat ekstrakurikuler: %w", err)
	}
	defer rows.Close()

	items := make([]ExtracurricularGrade, 0)
	for rows.Next() {
		var g ExtracurricularGrade
		if scanErr := rows.Scan(&g.ID, &g.ExtracurricularID, &g.StudentProfileID, &g.StudentName,
			&g.AcademicYear, &g.Semester, &g.Predicate, &g.Description); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai nilai predikat ekstrakurikuler: %w", scanErr)
		}
		items = append(items, g)
	}
	return items, rows.Err()
}

// UpsertExtracurricularGradesBatch menyimpan/memperbarui nilai predikat (A/B/C/D) anggota ekskul sekaligus.
func (r *Repository) UpsertExtracurricularGradesBatch(ctx context.Context, extraID, academicYear string, semester int, gradedBy string, items []ExtracurricularGrade) (int, error) {
	if r.pool == nil {
		return 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return 0, fmt.Errorf("gagal memulai transaksi nilai ekskul: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO extracurricular_grades (extracurricular_id, student_profile_id, academic_year, semester, predicate, description, graded_by, updated_at)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::uuid, NOW())
			ON CONFLICT (extracurricular_id, student_profile_id, academic_year, semester) DO UPDATE SET
				predicate = EXCLUDED.predicate,
				description = EXCLUDED.description,
				graded_by = EXCLUDED.graded_by,
				updated_at = NOW()
		`, extraID, it.StudentProfileID, academicYear, semester, it.Predicate, it.Description, gradedBy)
	}
	res := tx.SendBatch(qCtx, batch)
	for range items {
		if _, execErr := res.Exec(); execErr != nil {
			_ = res.Close()
			return 0, fmt.Errorf("gagal menyimpan nilai ekskul: %w", execErr)
		}
	}
	if err := res.Close(); err != nil {
		return 0, fmt.Errorf("gagal menutup batch nilai ekskul: %w", err)
	}
	if err := tx.Commit(qCtx); err != nil {
		return 0, fmt.Errorf("gagal commit nilai ekskul: %w", err)
	}
	return len(items), nil
}
