package postgres

import (
	"context"
	"fmt"
)

// SupervisionRecord merepresentasikan kegiatan supervisi / PKKS oleh Kepala Sekolah.
type SupervisionRecord struct {
	ID              string   `json:"id"`
	TeacherID       string   `json:"teacherId"`
	SupervisorID    string   `json:"supervisorId"`
	AcademicYear    string   `json:"academicYear"`
	Semester        int      `json:"semester"`
	SupervisionType string   `json:"supervisionType"`
	VisitDate       string   `json:"visitDate"`
	Score           *float64 `json:"score,omitempty"`
	Notes           *string  `json:"notes,omitempty"`
	Status          string   `json:"status"`
}

func (r *Repository) ListSupervisions(ctx context.Context, academicYear string) ([]SupervisionRecord, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, teacher_id::text, supervisor_id::text, academic_year, semester,
		       supervision_type, visit_date::text, score, notes, status
		FROM supervision_records
		WHERE ($1 = '' OR academic_year = $1)
		ORDER BY visit_date DESC
		LIMIT 100
	`, academicYear)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar supervisi/PKKS: %w", err)
	}
	defer rows.Close()

	items := make([]SupervisionRecord, 0)
	for rows.Next() {
		var s SupervisionRecord
		if err := rows.Scan(&s.ID, &s.TeacherID, &s.SupervisorID, &s.AcademicYear, &s.Semester,
			&s.SupervisionType, &s.VisitDate, &s.Score, &s.Notes, &s.Status); err != nil {
			return nil, fmt.Errorf("gagal membaca baris supervisi: %w", err)
		}
		items = append(items, s)
	}
	return items, rows.Err()
}

func (r *Repository) CreateSupervision(ctx context.Context, supervisorID string, s SupervisionRecord) (SupervisionRecord, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	s.SupervisorID = supervisorID
	if s.SupervisionType == "" {
		s.SupervisionType = "PKKS"
	}
	if s.Status == "" {
		s.Status = "SCHEDULED"
	}
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO supervision_records (teacher_id, supervisor_id, academic_year, semester, supervision_type, visit_date, score, notes, status)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::date, $7, $8, $9)
		RETURNING id::text
	`, s.TeacherID, supervisorID, s.AcademicYear, s.Semester, s.SupervisionType, s.VisitDate, s.Score, s.Notes, s.Status).Scan(&s.ID)
	if err != nil {
		return SupervisionRecord{}, fmt.Errorf("gagal menyimpan supervisi/PKKS: %w", err)
	}
	return s, nil
}

func (r *Repository) UpdateSupervision(ctx context.Context, id string, score *float64, notes *string, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE supervision_records
		SET score = COALESCE($1, score), notes = COALESCE($2, notes), status = $3, updated_at = NOW()
		WHERE id = $4::uuid
	`, score, notes, status, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui supervisi/PKKS: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("data supervisi tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateSchedule(ctx context.Context, id, roomName, startTime, endTime string, dayOfWeek int) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE schedules
		SET room_name = NULLIF($1, ''), day_of_week = $2, start_time = $3::time, end_time = $4::time, updated_at = NOW()
		WHERE id = $5::uuid
	`, roomName, dayOfWeek, startTime, endTime, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui jadwal pelajaran: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("jadwal tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteSchedule(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM schedules WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus jadwal pelajaran: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("jadwal tidak ditemukan")
	}
	return nil
}

func (r *Repository) CreateTeacherTeachingDocument(ctx context.Context, teacherID, subjectID string, gradeLevel int, academicYear string, semester int, docType, title, fileKey string) (string, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	var id string
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO teaching_documents (teacher_id, subject_id, grade_level, academic_year, semester, doc_type, title, file_key, status)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, 'SUBMITTED')
		RETURNING id::text
	`, teacherID, subjectID, gradeLevel, academicYear, semester, docType, title, fileKey).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("gagal menyimpan perangkat ajar: %w", err)
	}
	return id, nil
}

func (r *Repository) UpdateJournal(ctx context.Context, id, teacherID, topic string, notes *string, absentCount int) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE lesson_journals
		SET topic = $1, notes = $2, absent_count = $3, updated_at = NOW()
		WHERE id = $4::uuid AND teacher_id = $5::uuid
	`, topic, notes, absentCount, id, teacherID)
	if err != nil {
		return fmt.Errorf("gagal memperbarui jurnal mengajar: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("jurnal tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteJournal(ctx context.Context, id, teacherID string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM lesson_journals WHERE id = $1::uuid AND teacher_id = $2::uuid`, id, teacherID)
	if err != nil {
		return fmt.Errorf("gagal menghapus jurnal mengajar: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("jurnal tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateCounselingLog(ctx context.Context, id, riskLevel, summary string, actionPlan *string, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE counseling_logs
		SET risk_level = $1, summary = $2, action_plan = $3, status = $4, updated_at = NOW()
		WHERE id = $5::uuid
	`, riskLevel, summary, actionPlan, status, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui log BK: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("log BK tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteCounselingLog(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM counseling_logs WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus log BK: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("log BK tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateCounselingReferralStatus(ctx context.Context, id, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE counseling_referrals SET status = $1, updated_at = NOW() WHERE id = $2::uuid
	`, status, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui status rujukan BK: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("rujukan BK tidak ditemukan")
	}
	return nil
}
