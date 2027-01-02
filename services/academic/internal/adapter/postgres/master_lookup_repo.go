package postgres

import (
	"context"
	"errors"
	"strings"
)

// LookupClass adalah item ringan dropdown kelas/rombel.
type LookupClass struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	GradeLevel   int    `json:"gradeLevel"`
	AcademicYear string `json:"academicYear"`
}

// LookupSubject adalah item ringan dropdown mata pelajaran.
type LookupSubject struct {
	ID        string  `json:"id"`
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	GroupName *string `json:"groupName,omitempty"`
}

// GetActiveAcademicYear mengambil satu tahun ajaran & semester aktif saat ini.
func (r *Repository) GetActiveAcademicYear(ctx context.Context) (AcademicYearRecord, error) {
	if r.pool == nil {
		return AcademicYearRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var rec AcademicYearRecord
	err := r.pool.QueryRow(qCtx, `
		SELECT id::text, name, active_semester, is_active, start_date::text, end_date::text
		FROM academic_years
		WHERE is_active = TRUE
		LIMIT 1
	`).Scan(&rec.ID, &rec.Name, &rec.ActiveSemester, &rec.IsActive, &rec.StartDate, &rec.EndDate)
	if err != nil {
		return AcademicYearRecord{}, err
	}
	return rec, nil
}

// ListClassesLookup mengembalikan daftar ringkas kelas/rombel.
func (r *Repository) ListClassesLookup(ctx context.Context, academicYear string) ([]LookupClass, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, name, grade_level, academic_year
		FROM classes
		WHERE ($1 = '' OR academic_year = $1)
		ORDER BY academic_year DESC, grade_level ASC, name ASC
	`, strings.TrimSpace(academicYear))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]LookupClass, 0)
	for rows.Next() {
		var it LookupClass
		if err := rows.Scan(&it.ID, &it.Name, &it.GradeLevel, &it.AcademicYear); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ListSubjectsLookup mengembalikan daftar ringkas mata pelajaran aktif.
func (r *Repository) ListSubjectsLookup(ctx context.Context) ([]LookupSubject, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, code, name, group_name
		FROM subjects
		WHERE is_active = TRUE
		ORDER BY code ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]LookupSubject, 0)
	for rows.Next() {
		var it LookupSubject
		if err := rows.Scan(&it.ID, &it.Code, &it.Name, &it.GroupName); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ErrAcademicMasterInUse dikembalikan saat master data akademik masih dipakai transaksi (FK 23503).
var ErrAcademicMasterInUse = errors.New("data master akademik masih digunakan oleh data transaksi")

// ClassExists memeriksa keberadaan class_id pada tabel master classes.
func (r *Repository) ClassExists(ctx context.Context, classID string) (bool, error) {
	if r.pool == nil {
		return false, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var exists bool
	if err := r.pool.QueryRow(qCtx, `SELECT EXISTS(SELECT 1 FROM classes WHERE id = $1::uuid)`, classID).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// SubjectExists memeriksa keberadaan subject_id aktif pada tabel master subjects.
func (r *Repository) SubjectExists(ctx context.Context, subjectID string) (bool, error) {
	if r.pool == nil {
		return false, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var exists bool
	if err := r.pool.QueryRow(qCtx, `SELECT EXISTS(SELECT 1 FROM subjects WHERE id = $1::uuid AND is_active = TRUE)`, subjectID).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}
