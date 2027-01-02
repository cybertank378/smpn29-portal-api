package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrExamScheduleConflict = errors.New("bentrok ruang ujian atau pengawas pada tanggal dan jam yang sama")
	ErrExamScheduleNotFound = errors.New("jadwal ujian tidak ditemukan")
)

// ExamSchedule merepresentasikan satu slot jadwal ujian & pengawas ruang.
type ExamSchedule struct {
	ID                 string  `json:"id"`
	AcademicYear       string  `json:"academicYear"`
	Semester           int     `json:"semester"`
	ExamType           string  `json:"examType"`
	GradeLevel         int     `json:"gradeLevel"`
	SubjectID          string  `json:"subjectId"`
	SubjectName        *string `json:"subjectName,omitempty"`
	ExamDate           string  `json:"examDate"`
	StartTime          string  `json:"startTime"`
	EndTime            string  `json:"endTime"`
	RoomName           *string `json:"roomName,omitempty"`
	ProctorTeacherID   *string `json:"proctorTeacherId,omitempty"`
	ProctorTeacherName *string `json:"proctorTeacherName,omitempty"`
}

// ListExamSchedules memuat daftar jadwal ujian dengan filter opsional.
func (r *Repository) ListExamSchedules(ctx context.Context, academicYear string, semester int, examType string, gradeLevel int, examDate string) ([]ExamSchedule, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT es.id::text, es.academic_year, es.semester, es.exam_type, es.grade_level,
		       es.subject_id::text, sub.name,
		       es.exam_date::text, es.start_time::text, es.end_time::text,
		       es.room_name, es.proctor_teacher_id::text, u.full_name
		FROM exam_schedules es
		INNER JOIN subjects sub ON sub.id = es.subject_id
		LEFT JOIN users u ON u.id = es.proctor_teacher_id
		WHERE ($1 = '' OR es.academic_year = $1)
		  AND ($2 = 0 OR es.semester = $2)
		  AND ($3 = '' OR es.exam_type = $3)
		  AND ($4 = 0 OR es.grade_level = $4)
		  AND ($5 = '' OR es.exam_date = $5::date)
		ORDER BY es.exam_date ASC, es.start_time ASC, es.grade_level ASC
	`, strings.TrimSpace(academicYear), semester, strings.ToUpper(strings.TrimSpace(examType)), gradeLevel, strings.TrimSpace(examDate))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat jadwal ujian: %w", err)
	}
	defer rows.Close()

	items := make([]ExamSchedule, 0)
	for rows.Next() {
		var es ExamSchedule
		if scanErr := rows.Scan(
			&es.ID, &es.AcademicYear, &es.Semester, &es.ExamType, &es.GradeLevel,
			&es.SubjectID, &es.SubjectName,
			&es.ExamDate, &es.StartTime, &es.EndTime,
			&es.RoomName, &es.ProctorTeacherID, &es.ProctorTeacherName,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai jadwal ujian: %w", scanErr)
		}
		items = append(items, es)
	}
	return items, rows.Err()
}

// HasExamScheduleConflict memeriksa bentrok ruang ujian atau guru pengawas pada tanggal dan rentang jam yang sama.
func (r *Repository) HasExamScheduleConflict(ctx context.Context, excludeID, examDate, startTime, endTime, roomName, proctorTeacherID string) (bool, error) {
	if r.pool == nil {
		return false, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	room := strings.TrimSpace(roomName)
	proctor := strings.TrimSpace(proctorTeacherID)
	if room == "" && proctor == "" {
		return false, nil
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var conflict bool
	err := r.pool.QueryRow(qCtx, `
		SELECT EXISTS (
			SELECT 1
			FROM exam_schedules
			WHERE exam_date = $1::date
			  AND start_time < $3::time
			  AND end_time > $2::time
			  AND ($6 = '' OR id::text <> $6)
			  AND (
			    ($4 <> '' AND room_name = $4)
			    OR ($5 <> '' AND proctor_teacher_id::text = $5)
			  )
		)
	`, examDate, startTime, endTime, room, proctor, strings.TrimSpace(excludeID)).Scan(&conflict)
	if err != nil {
		return false, fmt.Errorf("gagal memeriksa bentrok jadwal ujian: %w", err)
	}
	return conflict, nil
}

// CreateExamSchedule menyimpan jadwal ujian baru.
func (r *Repository) CreateExamSchedule(ctx context.Context, in ExamSchedule) (ExamSchedule, error) {
	if r.pool == nil {
		return ExamSchedule{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	err := r.pool.QueryRow(qCtx, `
		INSERT INTO exam_schedules (academic_year, semester, exam_type, grade_level, subject_id, exam_date, start_time, end_time, room_name, proctor_teacher_id)
		VALUES ($1, $2, $3, $4, $5::uuid, $6::date, $7::time, $8::time, NULLIF($9, ''), NULLIF($10, '')::uuid)
		RETURNING id::text
	`, in.AcademicYear, in.Semester, in.ExamType, in.GradeLevel, in.SubjectID,
		in.ExamDate, in.StartTime, in.EndTime, derefStr(in.RoomName), derefStr(in.ProctorTeacherID)).Scan(&in.ID)
	if err != nil {
		return ExamSchedule{}, fmt.Errorf("gagal menyimpan jadwal ujian: %w", err)
	}
	return in, nil
}

// UpdateExamSchedule memperbarui jadwal/ruang/pengawas ujian.
func (r *Repository) UpdateExamSchedule(ctx context.Context, id string, in ExamSchedule) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE exam_schedules
		SET exam_date = COALESCE(NULLIF($1, '')::date, exam_date),
		    start_time = COALESCE(NULLIF($2, '')::time, start_time),
		    end_time = COALESCE(NULLIF($3, '')::time, end_time),
		    room_name = COALESCE(NULLIF($4, ''), room_name),
		    proctor_teacher_id = COALESCE(NULLIF($5, '')::uuid, proctor_teacher_id)
		WHERE id = $6::uuid
	`, in.ExamDate, in.StartTime, in.EndTime, derefStr(in.RoomName), derefStr(in.ProctorTeacherID), id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui jadwal ujian: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrExamScheduleNotFound
	}
	return nil
}

// DeleteExamSchedule menghapus satu jadwal ujian.
func (r *Repository) DeleteExamSchedule(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM exam_schedules WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus jadwal ujian: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrExamScheduleNotFound
	}
	return nil
}
