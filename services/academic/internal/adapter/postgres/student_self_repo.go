package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

const MaxStudentExtracurriculars = 2

var (
	ErrExtracurricularNotFound           = errors.New("ekstrakurikuler tidak ditemukan")
	ErrExtracurricularInactive           = errors.New("ekstrakurikuler tidak sedang aktif")
	ErrExtracurricularAlreadyRegistered  = errors.New("siswa sudah terdaftar pada ekstrakurikuler ini")
	ErrExtracurricularMaxReached         = errors.New("batas maksimal ekstrakurikuler tercapai")
	ErrExtracurricularMembershipNotFound = errors.New("keanggotaan ekstrakurikuler tidak ditemukan")
)

// AvailableExtracurricular merepresentasikan ekstrakurikuler aktif beserta status keikutsertaan siswa.
type AvailableExtracurricular struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Schedule *string `json:"schedule,omitempty"`
	IsJoined bool    `json:"isJoined"`
}

// GetStudentProfileByUserID memuat data profil siswa milik user yang sedang login beserta info rombel & Wali Kelas.
func (r *Repository) GetStudentProfileByUserID(ctx context.Context, userID string) (domain.StudentProfile, error) {
	if r.pool == nil {
		return domain.StudentProfile{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var sp domain.StudentProfile
	err := r.pool.QueryRow(qCtx, `
		SELECT sp.id::text, sp.nis, sp.nisn, u.full_name, sp.gender,
		       c.id::text, c.name, c.academic_year,
		       ht.full_name, ht.email
		FROM student_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		LEFT JOIN classes c ON c.id = sp.current_class_id
		LEFT JOIN users ht ON ht.id = c.homeroom_teacher_id
		WHERE sp.user_id = $1::uuid
	`, userID).Scan(
		&sp.StudentProfileID, &sp.NIS, &sp.NISN, &sp.FullName, &sp.Gender,
		&sp.ClassID, &sp.ClassName, &sp.AcademicYear,
		&sp.HomeroomTeacherName, &sp.HomeroomTeacherEmail,
	)
	if err != nil {
		return domain.StudentProfile{}, fmt.Errorf("profil siswa tidak ditemukan: %w", err)
	}
	return sp, nil
}

// ListStudentSchedulesByUserID memuat jadwal pelajaran mingguan kelas siswa yang sedang login.
func (r *Repository) ListStudentSchedulesByUserID(ctx context.Context, userID string, dayOfWeek int, academicYear string, semester int) ([]domain.ScheduleItem, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var classID *string
	if err := r.pool.QueryRow(qCtx, `
		SELECT current_class_id::text
		FROM student_profiles
		WHERE user_id = $1::uuid
	`, userID).Scan(&classID); err != nil {
		return nil, fmt.Errorf("profil siswa tidak ditemukan: %w", err)
	}
	if classID == nil || *classID == "" {
		return []domain.ScheduleItem{}, nil
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, academic_year, semester, class_id::text, subject_id::text, teacher_id::text,
		       room_name, day_of_week, start_time::text, end_time::text
		FROM schedules
		WHERE class_id = $1::uuid
		  AND ($2 = 0 OR day_of_week = $2)
		  AND ($3 = '' OR academic_year = $3)
		  AND ($4 = 0 OR semester = $4)
		ORDER BY day_of_week ASC, start_time ASC
	`, *classID, dayOfWeek, strings.TrimSpace(academicYear), semester)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat jadwal pelajaran siswa: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ScheduleItem, 0)
	for rows.Next() {
		var s domain.ScheduleItem
		if scanErr := rows.Scan(&s.ID, &s.AcademicYear, &s.Semester, &s.ClassID, &s.SubjectID, &s.TeacherID,
			&s.RoomName, &s.DayOfWeek, &s.StartTime, &s.EndTime); scanErr != nil {
			return nil, fmt.Errorf("gagal membaca jadwal pelajaran siswa: %w", scanErr)
		}
		items = append(items, s)
	}
	return items, rows.Err()
}

// ListStudentLeaveRequests memuat riwayat pengajuan izin untuk satu siswa tertentu.
func (r *Repository) ListStudentLeaveRequests(ctx context.Context, studentProfileID, status string) ([]domain.LeaveRequest, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, start_date::text, end_date::text,
		       reason_type, reason_detail, attachment_key, status
		FROM leave_requests
		WHERE student_profile_id = $1::uuid
		  AND ($2 = '' OR status = $2)
		ORDER BY created_at DESC
	`, studentProfileID, strings.ToUpper(strings.TrimSpace(status)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat riwayat izin siswa: %w", err)
	}
	defer rows.Close()

	items := make([]domain.LeaveRequest, 0)
	for rows.Next() {
		var lr domain.LeaveRequest
		if scanErr := rows.Scan(&lr.ID, &lr.StudentProfileID, &lr.StartDate, &lr.EndDate, &lr.ReasonType, &lr.ReasonDetail, &lr.AttachmentFileKey, &lr.Status); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai riwayat izin siswa: %w", scanErr)
		}
		items = append(items, lr)
	}
	return items, rows.Err()
}

// ListAvailableExtracurriculars memuat ekstrakurikuler aktif beserta flag isJoined untuk siswa pada tahun ajaran terkait.
func (r *Repository) ListAvailableExtracurriculars(ctx context.Context, studentProfileID, academicYear string) ([]AvailableExtracurricular, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	year := strings.TrimSpace(academicYear)
	if year == "" {
		_ = r.pool.QueryRow(qCtx, `SELECT name FROM academic_years WHERE is_active = TRUE LIMIT 1`).Scan(&year)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT e.id::text, e.name, e.schedule,
		       EXISTS (
		           SELECT 1 FROM extracurricular_members em
		           WHERE em.extracurricular_id = e.id
		             AND em.student_profile_id = $1::uuid
		             AND ($2 = '' OR em.academic_year = $2)
		       ) AS is_joined
		FROM extracurriculars e
		WHERE e.is_active = TRUE
		ORDER BY e.name ASC
	`, studentProfileID, year)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar ekstrakurikuler tersedia: %w", err)
	}
	defer rows.Close()

	items := make([]AvailableExtracurricular, 0)
	for rows.Next() {
		var it AvailableExtracurricular
		if scanErr := rows.Scan(&it.ID, &it.Name, &it.Schedule, &it.IsJoined); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai ekstrakurikuler tersedia: %w", scanErr)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// RegisterStudentExtracurricular mendaftarkan siswa secara mandiri ke ekstrakurikuler dengan validasi aktif, duplikasi, dan batas maksimal.
func (r *Repository) RegisterStudentExtracurricular(ctx context.Context, studentProfileID, extracurricularID, academicYear string) (ChildExtracurricular, error) {
	if r.pool == nil {
		return ChildExtracurricular{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return ChildExtracurricular{}, fmt.Errorf("gagal memulai transaksi pendaftaran ekstrakurikuler: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	var name string
	var schedule *string
	var isActive bool
	err = tx.QueryRow(qCtx, `
		SELECT name, schedule, is_active
		FROM extracurriculars
		WHERE id = $1::uuid
	`, extracurricularID).Scan(&name, &schedule, &isActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ChildExtracurricular{}, ErrExtracurricularNotFound
		}
		return ChildExtracurricular{}, fmt.Errorf("gagal memeriksa ekstrakurikuler: %w", err)
	}
	if !isActive {
		return ChildExtracurricular{}, ErrExtracurricularInactive
	}

	var alreadyJoined bool
	if err := tx.QueryRow(qCtx, `
		SELECT EXISTS (
			SELECT 1 FROM extracurricular_members
			WHERE extracurricular_id = $1::uuid
			  AND student_profile_id = $2::uuid
			  AND academic_year = $3
		)
	`, extracurricularID, studentProfileID, academicYear).Scan(&alreadyJoined); err != nil {
		return ChildExtracurricular{}, fmt.Errorf("gagal memeriksa duplikasi ekstrakurikuler: %w", err)
	}
	if alreadyJoined {
		return ChildExtracurricular{}, ErrExtracurricularAlreadyRegistered
	}

	var activeCount int
	if err := tx.QueryRow(qCtx, `
		SELECT COUNT(*)
		FROM extracurricular_members em
		INNER JOIN extracurriculars e ON e.id = em.extracurricular_id
		WHERE em.student_profile_id = $1::uuid
		  AND em.academic_year = $2
		  AND e.is_active = TRUE
	`, studentProfileID, academicYear).Scan(&activeCount); err != nil {
		return ChildExtracurricular{}, fmt.Errorf("gagal menghitung ekstrakurikuler aktif siswa: %w", err)
	}
	if activeCount >= MaxStudentExtracurriculars {
		return ChildExtracurricular{}, ErrExtracurricularMaxReached
	}

	if _, err := tx.Exec(qCtx, `
		INSERT INTO extracurricular_members (extracurricular_id, student_profile_id, academic_year, member_role)
		VALUES ($1::uuid, $2::uuid, $3, 'MEMBER')
	`, extracurricularID, studentProfileID, academicYear); err != nil {
		return ChildExtracurricular{}, fmt.Errorf("gagal mendaftarkan siswa ke ekstrakurikuler: %w", err)
	}

	if err := tx.Commit(qCtx); err != nil {
		return ChildExtracurricular{}, fmt.Errorf("gagal commit pendaftaran ekstrakurikuler: %w", err)
	}

	return ChildExtracurricular{
		ID:           extracurricularID,
		Name:         name,
		Schedule:     schedule,
		AcademicYear: academicYear,
		Role:         "MEMBER",
	}, nil
}

// UnregisterStudentExtracurricular menghapus keanggotaan siswa dari suatu ekstrakurikuler pada tahun ajaran terkait.
func (r *Repository) UnregisterStudentExtracurricular(ctx context.Context, studentProfileID, extracurricularID, academicYear string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	year := strings.TrimSpace(academicYear)
	tag, err := r.pool.Exec(qCtx, `
		DELETE FROM extracurricular_members
		WHERE extracurricular_id = $1::uuid
		  AND student_profile_id = $2::uuid
		  AND ($3 = '' OR academic_year = $3)
	`, extracurricularID, studentProfileID, year)
	if err != nil {
		return fmt.Errorf("gagal membatalkan keanggotaan ekstrakurikuler: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrExtracurricularMembershipNotFound
	}
	return nil
}
