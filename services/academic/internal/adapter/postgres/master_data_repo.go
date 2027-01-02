package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// AcademicYearRecord merepresentasikan satu baris tabel academic_years.
type AcademicYearRecord struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	ActiveSemester int     `json:"activeSemester"`
	IsActive       bool    `json:"isActive"`
	StartDate      *string `json:"startDate,omitempty"`
	EndDate        *string `json:"endDate,omitempty"`
}

// ClassRecord merepresentasikan satu baris tabel classes.
type ClassRecord struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	GradeLevel        int     `json:"gradeLevel"`
	AcademicYear      string  `json:"academicYear"`
	HomeroomTeacherID *string `json:"homeroomTeacherId,omitempty"`
}

// SubjectRecord merepresentasikan satu baris tabel subjects.
type SubjectRecord struct {
	ID        string  `json:"id"`
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	GroupName *string `json:"groupName,omitempty"`
	IsActive  bool    `json:"isActive"`
}

// PromoteClassesInput adalah payload kenaikan kelas/kelulusan massal dalam 1 transaksi DB.
type PromoteClassesInput struct {
	SourceClassID string `json:"sourceClassId"`
	TargetClassID string `json:"targetClassId,omitempty"`
	Graduate      bool   `json:"graduate"`
}

// ListAcademicYears mengambil seluruh tahun ajaran terurut terbaru.
func (r *Repository) ListAcademicYears(ctx context.Context) ([]AcademicYearRecord, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, name, active_semester, is_active, start_date::text, end_date::text
		FROM academic_years
		ORDER BY is_active DESC, name DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar tahun ajaran: %w", err)
	}
	defer rows.Close()

	items := make([]AcademicYearRecord, 0)
	for rows.Next() {
		var rec AcademicYearRecord
		if scanErr := rows.Scan(&rec.ID, &rec.Name, &rec.ActiveSemester, &rec.IsActive, &rec.StartDate, &rec.EndDate); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai tahun ajaran: %w", scanErr)
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterasi tahun ajaran gagal: %w", err)
	}
	return items, nil
}

// CreateAcademicYear menyimpan tahun ajaran baru (nonaktif secara default).
func (r *Repository) CreateAcademicYear(ctx context.Context, input AcademicYearRecord) (AcademicYearRecord, error) {
	if r.pool == nil {
		return AcademicYearRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var created AcademicYearRecord
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO academic_years (name, active_semester, is_active, start_date, end_date)
		VALUES ($1, $2, FALSE, NULLIF($3, '')::date, NULLIF($4, '')::date)
		RETURNING id::text, name, active_semester, is_active, start_date::text, end_date::text
	`, strings.TrimSpace(input.Name), input.ActiveSemester, derefStr(input.StartDate), derefStr(input.EndDate)).
		Scan(&created.ID, &created.Name, &created.ActiveSemester, &created.IsActive, &created.StartDate, &created.EndDate)
	if err != nil {
		return AcademicYearRecord{}, fmt.Errorf("gagal membuat tahun ajaran: %w", err)
	}
	return created, nil
}

// ActivateAcademicYear menonaktifkan seluruh tahun ajaran lain lalu mengaktifkan id & semester secara atomik.
func (r *Repository) ActivateAcademicYear(ctx context.Context, id string, semester int) (AcademicYearRecord, error) {
	if r.pool == nil {
		return AcademicYearRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return AcademicYearRecord{}, fmt.Errorf("gagal memulai transaksi aktivasi tahun ajaran: %w", err)
	}
	defer func() {
		_ = tx.Rollback(qCtx)
	}()

	if _, err := tx.Exec(qCtx, `UPDATE academic_years SET is_active = FALSE WHERE is_active = TRUE`); err != nil {
		return AcademicYearRecord{}, fmt.Errorf("gagal menonaktifkan tahun ajaran lama: %w", err)
	}

	var updated AcademicYearRecord
	err = tx.QueryRow(qCtx, `
		UPDATE academic_years
		SET is_active = TRUE, active_semester = $2
		WHERE id = $1::uuid
		RETURNING id::text, name, active_semester, is_active, start_date::text, end_date::text
	`, id, semester).Scan(&updated.ID, &updated.Name, &updated.ActiveSemester, &updated.IsActive, &updated.StartDate, &updated.EndDate)
	if err != nil {
		return AcademicYearRecord{}, fmt.Errorf("gagal mengaktifkan tahun ajaran: %w", err)
	}

	if err := tx.Commit(qCtx); err != nil {
		return AcademicYearRecord{}, fmt.Errorf("gagal commit aktivasi tahun ajaran: %w", err)
	}
	return updated, nil
}

// ListClasses mengambil daftar rombel dengan filter opsional academicYear.
func (r *Repository) ListClasses(ctx context.Context, academicYear string) ([]ClassRecord, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, name, grade_level, academic_year, homeroom_teacher_id::text
		FROM classes
		WHERE ($1 = '' OR academic_year = $1)
		ORDER BY academic_year DESC, grade_level ASC, name ASC
	`, strings.TrimSpace(academicYear))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar kelas: %w", err)
	}
	defer rows.Close()

	items := make([]ClassRecord, 0)
	for rows.Next() {
		var rec ClassRecord
		if scanErr := rows.Scan(&rec.ID, &rec.Name, &rec.GradeLevel, &rec.AcademicYear, &rec.HomeroomTeacherID); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai kelas: %w", scanErr)
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterasi kelas gagal: %w", err)
	}
	return items, nil
}

// CreateClass menambahkan rombel baru.
func (r *Repository) CreateClass(ctx context.Context, input ClassRecord) (ClassRecord, error) {
	if r.pool == nil {
		return ClassRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var created ClassRecord
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO classes (name, grade_level, academic_year, homeroom_teacher_id)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid)
		RETURNING id::text, name, grade_level, academic_year, homeroom_teacher_id::text
	`, strings.TrimSpace(input.Name), input.GradeLevel, strings.TrimSpace(input.AcademicYear), derefStr(input.HomeroomTeacherID)).
		Scan(&created.ID, &created.Name, &created.GradeLevel, &created.AcademicYear, &created.HomeroomTeacherID)
	if err != nil {
		return ClassRecord{}, fmt.Errorf("gagal membuat kelas: %w", err)
	}
	return created, nil
}

// UpdateClass memperbarui data rombel.
func (r *Repository) UpdateClass(ctx context.Context, id string, input ClassRecord) (ClassRecord, error) {
	if r.pool == nil {
		return ClassRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var updated ClassRecord
	err := r.pool.QueryRow(qCtx, `
		UPDATE classes
		SET name = $2, grade_level = $3, academic_year = $4, homeroom_teacher_id = NULLIF($5, '')::uuid
		WHERE id = $1::uuid
		RETURNING id::text, name, grade_level, academic_year, homeroom_teacher_id::text
	`, id, strings.TrimSpace(input.Name), input.GradeLevel, strings.TrimSpace(input.AcademicYear), derefStr(input.HomeroomTeacherID)).
		Scan(&updated.ID, &updated.Name, &updated.GradeLevel, &updated.AcademicYear, &updated.HomeroomTeacherID)
	if err != nil {
		return ClassRecord{}, fmt.Errorf("gagal memperbarui kelas: %w", err)
	}
	return updated, nil
}

// DeleteClass menghapus rombel berdasarkan ID.
func (r *Repository) DeleteClass(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM classes WHERE id = $1::uuid`, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrAcademicMasterInUse
		}
		return fmt.Errorf("gagal menghapus kelas: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New("kelas tidak ditemukan")
	}
	return nil
}

// ListSubjects mengambil daftar mata pelajaran.
func (r *Repository) ListSubjects(ctx context.Context, activeOnly bool) ([]SubjectRecord, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, code, name, group_name, is_active
		FROM subjects
		WHERE ($1 = FALSE OR is_active = TRUE)
		ORDER BY code ASC
	`, activeOnly)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar mata pelajaran: %w", err)
	}
	defer rows.Close()

	items := make([]SubjectRecord, 0)
	for rows.Next() {
		var rec SubjectRecord
		if scanErr := rows.Scan(&rec.ID, &rec.Code, &rec.Name, &rec.GroupName, &rec.IsActive); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai mata pelajaran: %w", scanErr)
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterasi mata pelajaran gagal: %w", err)
	}
	return items, nil
}

// CreateSubject menambahkan mata pelajaran baru.
func (r *Repository) CreateSubject(ctx context.Context, input SubjectRecord) (SubjectRecord, error) {
	if r.pool == nil {
		return SubjectRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var created SubjectRecord
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO subjects (code, name, group_name, is_active)
		VALUES ($1, $2, NULLIF($3, ''), $4)
		RETURNING id::text, code, name, group_name, is_active
	`, strings.ToUpper(strings.TrimSpace(input.Code)), strings.TrimSpace(input.Name), derefStr(input.GroupName), input.IsActive).
		Scan(&created.ID, &created.Code, &created.Name, &created.GroupName, &created.IsActive)
	if err != nil {
		return SubjectRecord{}, fmt.Errorf("gagal membuat mata pelajaran: %w", err)
	}
	return created, nil
}

// UpdateSubject memperbarui mata pelajaran.
func (r *Repository) UpdateSubject(ctx context.Context, id string, input SubjectRecord) (SubjectRecord, error) {
	if r.pool == nil {
		return SubjectRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var updated SubjectRecord
	err := r.pool.QueryRow(qCtx, `
		UPDATE subjects
		SET code = $2, name = $3, group_name = NULLIF($4, ''), is_active = $5
		WHERE id = $1::uuid
		RETURNING id::text, code, name, group_name, is_active
	`, id, strings.ToUpper(strings.TrimSpace(input.Code)), strings.TrimSpace(input.Name), derefStr(input.GroupName), input.IsActive).
		Scan(&updated.ID, &updated.Code, &updated.Name, &updated.GroupName, &updated.IsActive)
	if err != nil {
		return SubjectRecord{}, fmt.Errorf("gagal memperbarui mata pelajaran: %w", err)
	}
	return updated, nil
}

// DeleteSubject menghapus mata pelajaran berdasarkan ID.
func (r *Repository) DeleteSubject(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM subjects WHERE id = $1::uuid`, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrAcademicMasterInUse
		}
		return fmt.Errorf("gagal menghapus mata pelajaran: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New("mata pelajaran tidak ditemukan")
	}
	return nil
}

// PromoteOrGraduateClass memindahkan seluruh siswa ACTIVE pada kelas asal ke kelas tujuan
// atau mengubah status mereka menjadi GRADUATED dalam 1 transaksi DB atomik.
func (r *Repository) PromoteOrGraduateClass(ctx context.Context, input PromoteClassesInput) (int64, error) {
	if r.pool == nil {
		return 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return 0, fmt.Errorf("gagal memulai transaksi kenaikan kelas: %w", err)
	}
	defer func() {
		_ = tx.Rollback(qCtx)
	}()

	var affected int64
	if input.Graduate {
		tag, execErr := tx.Exec(qCtx, `
			UPDATE student_profiles
			SET status = 'GRADUATED', current_class_id = NULL
			WHERE current_class_id = $1::uuid AND status = 'ACTIVE'
		`, input.SourceClassID)
		if execErr != nil {
			return 0, fmt.Errorf("gagal meluluskan siswa: %w", execErr)
		}
		affected = tag.RowsAffected()
	} else {
		tag, execErr := tx.Exec(qCtx, `
			UPDATE student_profiles
			SET current_class_id = $2::uuid
			WHERE current_class_id = $1::uuid AND status = 'ACTIVE'
		`, input.SourceClassID, input.TargetClassID)
		if execErr != nil {
			return 0, fmt.Errorf("gagal menaikkan kelas siswa: %w", execErr)
		}
		affected = tag.RowsAffected()
	}

	if err := tx.Commit(qCtx); err != nil {
		return 0, fmt.Errorf("gagal commit transaksi kenaikan kelas: %w", err)
	}
	return affected, nil
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
