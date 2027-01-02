package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// TeacherProfile menyimpan ringkasan profil GTK guru beserta jumlah kelas & mapel yang diampu.
type TeacherProfile struct {
	UserID           string  `json:"userId"`
	NIP              *string `json:"nip,omitempty"`
	NUPTK            *string `json:"nuptk,omitempty"`
	FullName         string  `json:"fullName"`
	PositionTitle    *string `json:"positionTitle,omitempty"`
	EmploymentStatus string  `json:"employmentStatus"`
	TotalClasses     int64   `json:"totalClasses"`
	TotalSubjects    int64   `json:"totalSubjects"`
}

// TeacherClassAssignment merepresentasikan kombinasi unik kelas & mata pelajaran yang diampu guru.
type TeacherClassAssignment struct {
	ClassID      string `json:"classId"`
	ClassName    string `json:"className"`
	SubjectID    string `json:"subjectId"`
	SubjectName  string `json:"subjectName"`
	AcademicYear string `json:"academicYear"`
	Semester     int    `json:"semester"`
}

// GetTeacherProfileByUserID memuat profil GTK guru yang login beserta ringkasan kelas & mapel yang diampu.
func (r *Repository) GetTeacherProfileByUserID(ctx context.Context, userID string) (TeacherProfile, error) {
	if r.pool == nil {
		return TeacherProfile{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var tp TeacherProfile
	err := r.pool.QueryRow(qCtx, `
		SELECT sp.user_id::text, sp.nip, sp.nuptk, u.full_name, sp.position_title, sp.employment_status,
		       (SELECT COUNT(DISTINCT s.class_id) FROM schedules s WHERE s.teacher_id = sp.user_id),
		       (SELECT COUNT(DISTINCT s.subject_id) FROM schedules s WHERE s.teacher_id = sp.user_id)
		FROM staff_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		WHERE sp.user_id = $1::uuid
	`, userID).Scan(
		&tp.UserID, &tp.NIP, &tp.NUPTK, &tp.FullName, &tp.PositionTitle, &tp.EmploymentStatus,
		&tp.TotalClasses, &tp.TotalSubjects,
	)
	if err != nil {
		return TeacherProfile{}, fmt.Errorf("profil GTK guru tidak ditemukan: %w", err)
	}
	return tp, nil
}

// ListTeacherSchedulesByUserID memuat jadwal mengajar mingguan milik guru dengan filter opsional.
func (r *Repository) ListTeacherSchedulesByUserID(ctx context.Context, teacherID string, dayOfWeek int, academicYear string, semester int) ([]domain.ScheduleItem, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, academic_year, semester, class_id::text, subject_id::text, teacher_id::text,
		       room_name, day_of_week, start_time::text, end_time::text
		FROM schedules
		WHERE teacher_id = $1::uuid
		  AND ($2 = 0 OR day_of_week = $2)
		  AND ($3 = '' OR academic_year = $3)
		  AND ($4 = 0 OR semester = $4)
		ORDER BY day_of_week ASC, start_time ASC
	`, teacherID, dayOfWeek, strings.TrimSpace(academicYear), semester)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat jadwal mengajar guru: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ScheduleItem, 0)
	for rows.Next() {
		var it domain.ScheduleItem
		if scanErr := rows.Scan(&it.ID, &it.AcademicYear, &it.Semester, &it.ClassID, &it.SubjectID, &it.TeacherID,
			&it.RoomName, &it.DayOfWeek, &it.StartTime, &it.EndTime); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai jadwal mengajar guru: %w", scanErr)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ListTeacherClassesByUserID memuat daftar unik kelas/rombel beserta mapel yang diampu oleh guru.
func (r *Repository) ListTeacherClassesByUserID(ctx context.Context, teacherID string) ([]TeacherClassAssignment, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT DISTINCT s.class_id::text, c.name, s.subject_id::text, sub.name, s.academic_year, s.semester
		FROM schedules s
		INNER JOIN classes c ON c.id = s.class_id
		INNER JOIN subjects sub ON sub.id = s.subject_id
		WHERE s.teacher_id = $1::uuid
		ORDER BY s.academic_year DESC, s.semester DESC, c.name ASC, sub.name ASC
	`, teacherID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar kelas yang diampu guru: %w", err)
	}
	defer rows.Close()

	items := make([]TeacherClassAssignment, 0)
	for rows.Next() {
		var it TeacherClassAssignment
		if scanErr := rows.Scan(&it.ClassID, &it.ClassName, &it.SubjectID, &it.SubjectName, &it.AcademicYear, &it.Semester); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai kelas yang diampu guru: %w", scanErr)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// IsTeacherAssignedToClass memeriksa apakah guru benar-benar mengajar di kelas tertentu.
func (r *Repository) IsTeacherAssignedToClass(ctx context.Context, teacherID, classID string) (bool, error) {
	if r.pool == nil {
		return false, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var ok bool
	err := r.pool.QueryRow(qCtx, `
		SELECT EXISTS (
			SELECT 1 FROM schedules
			WHERE teacher_id = $1::uuid AND class_id = $2::uuid
		)
	`, teacherID, classID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("gagal memverifikasi penugasan mengajar guru: %w", err)
	}
	return ok, nil
}

// ListClassActiveStudents memuat daftar siswa aktif dalam satu rombel untuk absensi dan penilaian.
func (r *Repository) ListClassActiveStudents(ctx context.Context, classID string) ([]domain.HomeroomStudent, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT sp.id::text, sp.nis, u.full_name, sp.gender, sp.current_class_id::text, sp.status
		FROM student_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		WHERE sp.current_class_id = $1::uuid AND sp.status = 'ACTIVE'
		ORDER BY u.full_name ASC
	`, classID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar siswa aktif kelas: %w", err)
	}
	defer rows.Close()

	items := make([]domain.HomeroomStudent, 0)
	for rows.Next() {
		var s domain.HomeroomStudent
		if scanErr := rows.Scan(&s.ID, &s.NIS, &s.FullName, &s.Gender, &s.ClassID, &s.Status); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai siswa aktif kelas: %w", scanErr)
		}
		items = append(items, s)
	}
	return items, rows.Err()
}
