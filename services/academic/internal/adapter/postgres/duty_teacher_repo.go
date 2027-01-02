package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrDutyScheduleDuplicate = errors.New("guru sudah terjadwal piket pada hari tersebut")
	ErrDutyRecordNotFound    = errors.New("data operasional piket tidak ditemukan")
)

// DutyTeacherSchedule merepresentasikan jadwal piket guru harian.
type DutyTeacherSchedule struct {
	ID            string  `json:"id"`
	AcademicYear  string  `json:"academicYear"`
	Semester      int     `json:"semester"`
	DayOfWeek     int     `json:"dayOfWeek"`
	TeacherID     string  `json:"teacherId"`
	TeacherName   *string `json:"teacherName,omitempty"`
	IsCoordinator bool    `json:"isCoordinator"`
}

// TeacherAbsence merepresentasikan catatan guru tidak hadir & pengganti/tugas kelas.
type TeacherAbsence struct {
	ID                  string  `json:"id"`
	AbsenceDate         string  `json:"absenceDate"`
	TeacherID           string  `json:"teacherId"`
	TeacherName         *string `json:"teacherName,omitempty"`
	ScheduleID          *string `json:"scheduleId,omitempty"`
	Reason              string  `json:"reason"`
	SubstituteTeacherID *string `json:"substituteTeacherId,omitempty"`
	TaskNotes           *string `json:"taskNotes,omitempty"`
	RecordedBy          *string `json:"recordedBy,omitempty"`
}

// StudentGatePass merepresentasikan catatan siswa datang terlambat atau izin pulang awal.
type StudentGatePass struct {
	ID               string  `json:"id"`
	PassDate         string  `json:"passDate"`
	StudentProfileID string  `json:"studentProfileId"`
	StudentName      *string `json:"studentName,omitempty"`
	PassType         string  `json:"passType"`
	PassTime         string  `json:"passTime"`
	Reason           string  `json:"reason"`
	PickedUpBy       *string `json:"pickedUpBy,omitempty"`
	RecordedBy       *string `json:"recordedBy,omitempty"`
}

// DutyLog merepresentasikan jurnal kejadian / buku tamu piket.
type DutyLog struct {
	ID            string  `json:"id"`
	LogDate       string  `json:"logDate"`
	Category      string  `json:"category"`
	VisitorName   *string `json:"visitorName,omitempty"`
	VisitorOrigin *string `json:"visitorOrigin,omitempty"`
	Description   string  `json:"description"`
	RecordedBy    *string `json:"recordedBy,omitempty"`
}

// DutyTeacherTodaySummary adalah ringkasan operasional piket hari ini.
type DutyTeacherTodaySummary struct {
	Date            string                `json:"date"`
	DayOfWeek       int                   `json:"dayOfWeek"`
	DutyTeachers    []DutyTeacherSchedule `json:"dutyTeachers"`
	TeacherAbsences []TeacherAbsence      `json:"teacherAbsences"`
	GatePasses      []StudentGatePass     `json:"gatePasses"`
	Logs            []DutyLog             `json:"logs"`
}

// IsTeacherOnDutyToday memeriksa apakah guru terjadwal piket pada hari ini.
func (r *Repository) IsTeacherOnDutyToday(ctx context.Context, teacherID string, dayOfWeek int) (bool, error) {
	if r.pool == nil {
		return false, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var ok bool
	err := r.pool.QueryRow(qCtx, `
		SELECT EXISTS (
			SELECT 1
			FROM duty_teacher_schedules dts
			WHERE dts.teacher_id = $1::uuid
			  AND dts.day_of_week = $2
			  AND (
			    NOT EXISTS (SELECT 1 FROM academic_years WHERE is_active = TRUE)
			    OR EXISTS (
			      SELECT 1 FROM academic_years ay
			      WHERE ay.is_active = TRUE
			        AND ay.name = dts.academic_year
			        AND ay.active_semester = dts.semester
			    )
			  )
		)
	`, teacherID, dayOfWeek).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("gagal memeriksa jadwal piket guru: %w", err)
	}
	return ok, nil
}

// ListDutySchedules memuat daftar jadwal piket dengan filter opsional.
func (r *Repository) ListDutySchedules(ctx context.Context, academicYear string, semester, dayOfWeek int) ([]DutyTeacherSchedule, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT dts.id::text, dts.academic_year, dts.semester, dts.day_of_week,
		       dts.teacher_id::text, u.full_name, dts.is_coordinator
		FROM duty_teacher_schedules dts
		INNER JOIN users u ON u.id = dts.teacher_id
		WHERE ($1 = '' OR dts.academic_year = $1)
		  AND ($2 = 0 OR dts.semester = $2)
		  AND ($3 = 0 OR dts.day_of_week = $3)
		ORDER BY dts.day_of_week ASC, dts.is_coordinator DESC, u.full_name ASC
	`, strings.TrimSpace(academicYear), semester, dayOfWeek)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat jadwal guru piket: %w", err)
	}
	defer rows.Close()

	items := make([]DutyTeacherSchedule, 0)
	for rows.Next() {
		var it DutyTeacherSchedule
		if scanErr := rows.Scan(&it.ID, &it.AcademicYear, &it.Semester, &it.DayOfWeek,
			&it.TeacherID, &it.TeacherName, &it.IsCoordinator); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai jadwal guru piket: %w", scanErr)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// CreateDutySchedule menetapkan guru piket pada hari tertentu.
func (r *Repository) CreateDutySchedule(ctx context.Context, in DutyTeacherSchedule) (DutyTeacherSchedule, error) {
	if r.pool == nil {
		return DutyTeacherSchedule{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	err := r.pool.QueryRow(qCtx, `
		INSERT INTO duty_teacher_schedules (academic_year, semester, day_of_week, teacher_id, is_coordinator)
		VALUES ($1, $2, $3, $4::uuid, $5)
		RETURNING id::text
	`, in.AcademicYear, in.Semester, in.DayOfWeek, in.TeacherID, in.IsCoordinator).Scan(&in.ID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return DutyTeacherSchedule{}, ErrDutyScheduleDuplicate
		}
		return DutyTeacherSchedule{}, fmt.Errorf("gagal menyimpan jadwal guru piket: %w", err)
	}
	return in, nil
}

// DeleteDutySchedule menghapus jadwal guru piket.
func (r *Repository) DeleteDutySchedule(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM duty_teacher_schedules WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus jadwal guru piket: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDutyRecordNotFound
	}
	return nil
}

// GetDutyTeacherToday memuat ringkasan piket hari ini.
func (r *Repository) GetDutyTeacherToday(ctx context.Context, date string, dayOfWeek int) (DutyTeacherTodaySummary, error) {
	teachers, err := r.ListDutySchedules(ctx, "", 0, dayOfWeek)
	if err != nil {
		return DutyTeacherTodaySummary{}, err
	}
	absences, err := r.ListTeacherAbsences(ctx, date)
	if err != nil {
		return DutyTeacherTodaySummary{}, err
	}
	passes, err := r.ListStudentGatePasses(ctx, date, "")
	if err != nil {
		return DutyTeacherTodaySummary{}, err
	}
	logs, err := r.ListDutyLogs(ctx, date, "")
	if err != nil {
		return DutyTeacherTodaySummary{}, err
	}
	return DutyTeacherTodaySummary{
		Date:            date,
		DayOfWeek:       dayOfWeek,
		DutyTeachers:    teachers,
		TeacherAbsences: absences,
		GatePasses:      passes,
		Logs:            logs,
	}, nil
}

// ListTeacherAbsences memuat daftar guru tidak hadir pada tanggal tertentu (opsional).
func (r *Repository) ListTeacherAbsences(ctx context.Context, date string) ([]TeacherAbsence, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT ta.id::text, ta.absence_date::text, ta.teacher_id::text, u.full_name,
		       ta.schedule_id::text, ta.reason, ta.substitute_teacher_id::text, ta.task_notes, ta.recorded_by::text
		FROM teacher_absences ta
		INNER JOIN users u ON u.id = ta.teacher_id
		WHERE ($1 = '' OR ta.absence_date = $1::date)
		ORDER BY ta.absence_date DESC, ta.created_at DESC
	`, strings.TrimSpace(date))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar guru tidak hadir: %w", err)
	}
	defer rows.Close()

	items := make([]TeacherAbsence, 0)
	for rows.Next() {
		var a TeacherAbsence
		if scanErr := rows.Scan(&a.ID, &a.AbsenceDate, &a.TeacherID, &a.TeacherName,
			&a.ScheduleID, &a.Reason, &a.SubstituteTeacherID, &a.TaskNotes, &a.RecordedBy); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai catatan guru tidak hadir: %w", scanErr)
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

// CreateTeacherAbsence mencatat guru tidak hadir beserta pengganti/tugas kelas.
func (r *Repository) CreateTeacherAbsence(ctx context.Context, recordedBy string, in TeacherAbsence) (TeacherAbsence, error) {
	if r.pool == nil {
		return TeacherAbsence{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	in.RecordedBy = &recordedBy
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO teacher_absences (absence_date, teacher_id, schedule_id, reason, substitute_teacher_id, task_notes, recorded_by)
		VALUES ($1::date, $2::uuid, NULLIF($3, '')::uuid, $4, NULLIF($5, '')::uuid, $6, $7::uuid)
		RETURNING id::text
	`, in.AbsenceDate, in.TeacherID, derefStr(in.ScheduleID), in.Reason, derefStr(in.SubstituteTeacherID), in.TaskNotes, recordedBy).Scan(&in.ID)
	if err != nil {
		return TeacherAbsence{}, fmt.Errorf("gagal menyimpan catatan guru tidak hadir: %w", err)
	}
	return in, nil
}

// UpdateTeacherAbsence memperbarui guru pengganti, alasan, atau tugas kelas.
func (r *Repository) UpdateTeacherAbsence(ctx context.Context, id, reason, substituteTeacherID string, taskNotes *string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE teacher_absences
		SET reason = COALESCE(NULLIF($1, ''), reason),
		    substitute_teacher_id = COALESCE(NULLIF($2, '')::uuid, substitute_teacher_id),
		    task_notes = COALESCE($3, task_notes)
		WHERE id = $4::uuid
	`, strings.ToUpper(strings.TrimSpace(reason)), strings.TrimSpace(substituteTeacherID), taskNotes, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui catatan guru tidak hadir: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDutyRecordNotFound
	}
	return nil
}

// ListStudentGatePasses memuat daftar siswa terlambat / izin pulang awal.
func (r *Repository) ListStudentGatePasses(ctx context.Context, date, passType string) ([]StudentGatePass, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT gp.id::text, gp.pass_date::text, gp.student_profile_id::text, u.full_name,
		       gp.pass_type, gp.pass_time::text, gp.reason, gp.picked_up_by, gp.recorded_by::text
		FROM student_gate_passes gp
		INNER JOIN student_profiles sp ON sp.id = gp.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		WHERE ($1 = '' OR gp.pass_date = $1::date)
		  AND ($2 = '' OR gp.pass_type = $2)
		ORDER BY gp.pass_date DESC, gp.created_at DESC
	`, strings.TrimSpace(date), strings.ToUpper(strings.TrimSpace(passType)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat izin gerbang siswa: %w", err)
	}
	defer rows.Close()

	items := make([]StudentGatePass, 0)
	for rows.Next() {
		var gp StudentGatePass
		if scanErr := rows.Scan(&gp.ID, &gp.PassDate, &gp.StudentProfileID, &gp.StudentName,
			&gp.PassType, &gp.PassTime, &gp.Reason, &gp.PickedUpBy, &gp.RecordedBy); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai izin gerbang siswa: %w", scanErr)
		}
		items = append(items, gp)
	}
	return items, rows.Err()
}

// CreateStudentGatePass mencatat siswa datang terlambat atau izin pulang lebih awal.
func (r *Repository) CreateStudentGatePass(ctx context.Context, recordedBy string, in StudentGatePass) (StudentGatePass, error) {
	if r.pool == nil {
		return StudentGatePass{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	in.RecordedBy = &recordedBy
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO student_gate_passes (pass_date, student_profile_id, pass_type, pass_time, reason, picked_up_by, recorded_by)
		VALUES ($1::date, $2::uuid, $3, $4::time, $5, $6, $7::uuid)
		RETURNING id::text
	`, in.PassDate, in.StudentProfileID, in.PassType, in.PassTime, in.Reason, in.PickedUpBy, recordedBy).Scan(&in.ID)
	if err != nil {
		return StudentGatePass{}, fmt.Errorf("gagal menyimpan izin gerbang siswa: %w", err)
	}
	return in, nil
}

// ListDutyLogs memuat jurnal kejadian & buku tamu piket.
func (r *Repository) ListDutyLogs(ctx context.Context, date, category string) ([]DutyLog, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, log_date::text, category, visitor_name, visitor_origin, description, recorded_by::text
		FROM duty_logs
		WHERE ($1 = '' OR log_date = $1::date)
		  AND ($2 = '' OR category = $2)
		ORDER BY log_date DESC, created_at DESC
	`, strings.TrimSpace(date), strings.ToUpper(strings.TrimSpace(category)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat jurnal piket: %w", err)
	}
	defer rows.Close()

	items := make([]DutyLog, 0)
	for rows.Next() {
		var l DutyLog
		if scanErr := rows.Scan(&l.ID, &l.LogDate, &l.Category, &l.VisitorName, &l.VisitorOrigin, &l.Description, &l.RecordedBy); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai jurnal piket: %w", scanErr)
		}
		items = append(items, l)
	}
	return items, rows.Err()
}

// CreateDutyLog menambahkan entri buku tamu atau jurnal kejadian piket.
func (r *Repository) CreateDutyLog(ctx context.Context, recordedBy string, in DutyLog) (DutyLog, error) {
	if r.pool == nil {
		return DutyLog{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	in.RecordedBy = &recordedBy
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO duty_logs (log_date, category, visitor_name, visitor_origin, description, recorded_by)
		VALUES ($1::date, $2, $3, $4, $5, $6::uuid)
		RETURNING id::text
	`, in.LogDate, in.Category, in.VisitorName, in.VisitorOrigin, in.Description, recordedBy).Scan(&in.ID)
	if err != nil {
		return DutyLog{}, fmt.Errorf("gagal menyimpan jurnal piket: %w", err)
	}
	return in, nil
}

// DeleteDutyLog menghapus entri jurnal piket.
func (r *Repository) DeleteDutyLog(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM duty_logs WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus jurnal piket: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDutyRecordNotFound
	}
	return nil
}
