package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrTeachingAssignmentDuplicate = errors.New("mapel pada kelas ini sudah memiliki guru pengampu")
	ErrTeachingAssignmentNotFound  = errors.New("penugasan mengajar tidak ditemukan")
)

// TeachingAssignment merepresentasikan satu baris SK pembagian tugas mengajar guru.
type TeachingAssignment struct {
	ID           string  `json:"id"`
	AcademicYear string  `json:"academicYear"`
	Semester     int     `json:"semester"`
	TeacherID    string  `json:"teacherId"`
	TeacherName  *string `json:"teacherName,omitempty"`
	SubjectID    string  `json:"subjectId"`
	SubjectName  *string `json:"subjectName,omitempty"`
	ClassID      string  `json:"classId"`
	ClassName    *string `json:"className,omitempty"`
	WeeklyHours  int     `json:"weeklyHours"`
}

// TeacherWorkloadSummary merangkum beban Jam Pelajaran (JP) mingguan per guru.
type TeacherWorkloadSummary struct {
	TeacherID        string `json:"teacherId"`
	TeacherName      string `json:"teacherName"`
	TotalWeeklyHours int64  `json:"totalWeeklyHours"`
	TotalClasses     int64  `json:"totalClasses"`
	MeetsMin24Hours  bool   `json:"meetsMin24Hours"`
}

// ListTeachingAssignments memuat daftar penugasan mengajar dengan filter opsional.
func (r *Repository) ListTeachingAssignments(ctx context.Context, academicYear string, semester int, teacherID, classID string) ([]TeachingAssignment, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT ta.id::text, ta.academic_year, ta.semester,
		       ta.teacher_id::text, u.full_name,
		       ta.subject_id::text, sub.name,
		       ta.class_id::text, c.name,
		       ta.weekly_hours
		FROM teaching_assignments ta
		INNER JOIN users u ON u.id = ta.teacher_id
		INNER JOIN subjects sub ON sub.id = ta.subject_id
		INNER JOIN classes c ON c.id = ta.class_id
		WHERE ($1 = '' OR ta.academic_year = $1)
		  AND ($2 = 0 OR ta.semester = $2)
		  AND ($3 = '' OR ta.teacher_id::text = $3)
		  AND ($4 = '' OR ta.class_id::text = $4)
		ORDER BY ta.academic_year DESC, ta.semester DESC, c.name ASC, sub.name ASC
	`, strings.TrimSpace(academicYear), semester, strings.TrimSpace(teacherID), strings.TrimSpace(classID))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar penugasan mengajar: %w", err)
	}
	defer rows.Close()

	items := make([]TeachingAssignment, 0)
	for rows.Next() {
		var it TeachingAssignment
		if scanErr := rows.Scan(
			&it.ID, &it.AcademicYear, &it.Semester,
			&it.TeacherID, &it.TeacherName,
			&it.SubjectID, &it.SubjectName,
			&it.ClassID, &it.ClassName,
			&it.WeeklyHours,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai penugasan mengajar: %w", scanErr)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// CreateTeachingAssignment menyimpan penugasan mengajar baru (anti duplikat mapel+kelas).
func (r *Repository) CreateTeachingAssignment(ctx context.Context, in TeachingAssignment) (TeachingAssignment, error) {
	if r.pool == nil {
		return TeachingAssignment{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	err := r.pool.QueryRow(qCtx, `
		INSERT INTO teaching_assignments (academic_year, semester, teacher_id, subject_id, class_id, weekly_hours)
		VALUES ($1, $2, $3::uuid, $4::uuid, $5::uuid, $6)
		RETURNING id::text
	`, in.AcademicYear, in.Semester, in.TeacherID, in.SubjectID, in.ClassID, in.WeeklyHours).Scan(&in.ID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return TeachingAssignment{}, ErrTeachingAssignmentDuplicate
		}
		return TeachingAssignment{}, fmt.Errorf("gagal menyimpan penugasan mengajar: %w", err)
	}
	return in, nil
}

// UpdateTeachingAssignment memperbarui guru pengampu atau jumlah JP mingguan.
func (r *Repository) UpdateTeachingAssignment(ctx context.Context, id, teacherID string, weeklyHours int) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE teaching_assignments
		SET teacher_id = COALESCE(NULLIF($1, '')::uuid, teacher_id),
		    weekly_hours = CASE WHEN $2 > 0 THEN $2 ELSE weekly_hours END
		WHERE id = $3::uuid
	`, strings.TrimSpace(teacherID), weeklyHours, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui penugasan mengajar: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTeachingAssignmentNotFound
	}
	return nil
}

// DeleteTeachingAssignment menghapus satu penugasan mengajar.
func (r *Repository) DeleteTeachingAssignment(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM teaching_assignments WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus penugasan mengajar: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTeachingAssignmentNotFound
	}
	return nil
}

// GetTeacherWorkloads menghitung rekap total beban JP per guru pada tahun ajaran & semester tertentu.
func (r *Repository) GetTeacherWorkloads(ctx context.Context, academicYear string, semester int) ([]TeacherWorkloadSummary, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT ta.teacher_id::text, u.full_name,
		       COALESCE(SUM(ta.weekly_hours), 0) AS total_hours,
		       COUNT(DISTINCT ta.class_id) AS total_classes
		FROM teaching_assignments ta
		INNER JOIN users u ON u.id = ta.teacher_id
		WHERE ($1 = '' OR ta.academic_year = $1)
		  AND ($2 = 0 OR ta.semester = $2)
		GROUP BY ta.teacher_id, u.full_name
		ORDER BY total_hours DESC, u.full_name ASC
	`, strings.TrimSpace(academicYear), semester)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat rekap beban JP guru: %w", err)
	}
	defer rows.Close()

	items := make([]TeacherWorkloadSummary, 0)
	for rows.Next() {
		var w TeacherWorkloadSummary
		if scanErr := rows.Scan(&w.TeacherID, &w.TeacherName, &w.TotalWeeklyHours, &w.TotalClasses); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai rekap beban JP guru: %w", scanErr)
		}
		w.MeetsMin24Hours = w.TotalWeeklyHours >= 24
		items = append(items, w)
	}
	return items, rows.Err()
}
