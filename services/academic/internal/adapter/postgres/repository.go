package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

const queryTimeout = 5 * time.Second

// Repository mengimplementasikan domain.AcademicRepository dengan pgxpool (PgBouncer mode transaction).
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository membuat instance Repository akademik baru.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// GetExecutiveKPI menghitung metrik ringkas dashboard Kepala Sekolah.
func (r *Repository) GetExecutiveKPI(ctx context.Context) (domain.ExecutiveKPI, error) {
	if r.pool == nil {
		return domain.ExecutiveKPI{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var kpi domain.ExecutiveKPI
	err := r.pool.QueryRow(qCtx, `
		SELECT
			(SELECT COUNT(*) FROM student_profiles WHERE status = 'ACTIVE'),
			(SELECT COUNT(*) FROM staff_profiles),
			(SELECT COUNT(*) FROM classes),
			(SELECT COUNT(*) FROM approval_requests WHERE status = 'PENDING'),
			(SELECT COUNT(*) FROM counseling_logs WHERE risk_level = 'HIGH' AND status IN ('OPEN', 'MONITORING'))
	`).Scan(&kpi.ActiveStudents, &kpi.TotalStaff, &kpi.TotalClasses, &kpi.PendingApprovals, &kpi.OpenEWSAlerts)
	if err != nil {
		return domain.ExecutiveKPI{}, fmt.Errorf("gagal memuat KPI eksekutif: %w", err)
	}
	return kpi, nil
}

// ListApprovals mengembalikan daftar permintaan persetujuan.
func (r *Repository) ListApprovals(ctx context.Context, status string) ([]domain.ApprovalItem, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, entity_type, entity_id::text, title, status, notes, decided_at, created_at
		FROM approval_requests
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT 100
	`, status)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar approval: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ApprovalItem, 0)
	for rows.Next() {
		var it domain.ApprovalItem
		if err := rows.Scan(&it.ID, &it.EntityType, &it.EntityID, &it.Title, &it.Status, &it.Notes, &it.DecidedAt, &it.CreatedAt); err != nil {
			return nil, fmt.Errorf("gagal membaca baris approval: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("kesalahan iterasi approval: %w", err)
	}
	return items, nil
}

// DecideApproval memperbarui keputusan persetujuan pimpinan.
func (r *Repository) DecideApproval(ctx context.Context, id, approverID, status, notes string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	_, err := r.pool.Exec(qCtx, `
		UPDATE approval_requests
		SET status = $1, approver_id = $2::uuid, decision_notes = NULLIF($3, ''), decided_at = NOW()
		WHERE id = $4::uuid
	`, status, approverID, notes, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui status approval: %w", err)
	}
	return nil
}

// ListEWSAlerts mengidentifikasi siswa berisiko berdasarkan absensi dan poin pelanggaran.
func (r *Repository) ListEWSAlerts(ctx context.Context) ([]domain.EWSAlert, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		WITH absent_agg AS (
			SELECT student_profile_id, COUNT(*) AS absent_30d
			FROM attendances
			WHERE status = 'ABSENT' AND date >= CURRENT_DATE - INTERVAL '30 days'
			GROUP BY student_profile_id
		),
		violation_agg AS (
			SELECT student_profile_id, SUM(points) AS violation_pts
			FROM discipline_points
			WHERE point_type = 'VIOLATION'
			GROUP BY student_profile_id
		)
		SELECT
			sp.id::text,
			u.full_name,
			COALESCE(aa.absent_30d, 0) AS absent_30d,
			COALESCE(va.violation_pts, 0) AS violation_pts
		FROM student_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		LEFT JOIN absent_agg aa ON aa.student_profile_id = sp.id
		LEFT JOIN violation_agg va ON va.student_profile_id = sp.id
		WHERE sp.status = 'ACTIVE'
		  AND (COALESCE(aa.absent_30d, 0) >= 3 OR COALESCE(va.violation_pts, 0) >= 25)
		ORDER BY absent_30d DESC, violation_pts DESC
		LIMIT 50
	`)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat peringatan EWS: %w", err)
	}
	defer rows.Close()

	alerts := make([]domain.EWSAlert, 0)
	for rows.Next() {
		var a domain.EWSAlert
		if err := rows.Scan(&a.StudentProfileID, &a.StudentName, &a.AbsentDays30d, &a.ViolationPoints); err != nil {
			return nil, fmt.Errorf("gagal membaca baris EWS: %w", err)
		}
		if a.AbsentDays30d >= 5 || a.ViolationPoints >= 50 {
			a.RiskLevel = "HIGH"
		} else if a.AbsentDays30d >= 3 || a.ViolationPoints >= 25 {
			a.RiskLevel = "MEDIUM"
		} else {
			continue
		}
		alerts = append(alerts, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("kesalahan iterasi EWS: %w", err)
	}
	return alerts, nil
}

// ListSchedules memuat jadwal pelajaran dengan filter opsional classId/teacherId.
func (r *Repository) ListSchedules(ctx context.Context, classID, teacherID string) ([]domain.ScheduleItem, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, academic_year, semester, class_id::text, subject_id::text, teacher_id::text,
		       room_name, day_of_week, start_time::text, end_time::text
		FROM schedules
		WHERE ($1 = '' OR class_id = $1::uuid)
		  AND ($2 = '' OR teacher_id = $2::uuid)
		ORDER BY day_of_week ASC, start_time ASC
	`, classID, teacherID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat jadwal pelajaran: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ScheduleItem, 0)
	for rows.Next() {
		var it domain.ScheduleItem
		if err := rows.Scan(&it.ID, &it.AcademicYear, &it.Semester, &it.ClassID, &it.SubjectID, &it.TeacherID,
			&it.RoomName, &it.DayOfWeek, &it.StartTime, &it.EndTime); err != nil {
			return nil, fmt.Errorf("gagal membaca baris jadwal: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("kesalahan iterasi jadwal: %w", err)
	}
	return items, nil
}

// HasScheduleConflict memeriksa bentrok kelas, guru, atau ruang pada hari dan jam yang sama.
func (r *Repository) HasScheduleConflict(ctx context.Context, item domain.ScheduleItem) (bool, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var room string
	if item.RoomName != nil {
		room = *item.RoomName
	}

	var exists bool
	err := r.pool.QueryRow(qCtx, `
		SELECT EXISTS (
			SELECT 1 FROM schedules
			WHERE academic_year = $1
			  AND semester = $2
			  AND day_of_week = $3
			  AND start_time < $5::time
			  AND end_time > $4::time
			  AND (
				  class_id = $6::uuid
				  OR teacher_id = $7::uuid
				  OR ($8 <> '' AND room_name = $8)
			  )
		)
	`, item.AcademicYear, item.Semester, item.DayOfWeek, item.StartTime, item.EndTime,
		item.ClassID, item.TeacherID, room).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("gagal memeriksa bentrok jadwal: %w", err)
	}
	return exists, nil
}

// CreateSchedule menambahkan slot jadwal pelajaran baru.
func (r *Repository) CreateSchedule(ctx context.Context, item domain.ScheduleItem) (domain.ScheduleItem, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	err := r.pool.QueryRow(qCtx, `
		INSERT INTO schedules (academic_year, semester, class_id, subject_id, teacher_id, room_name, day_of_week, start_time, end_time)
		VALUES ($1, $2, $3::uuid, $4::uuid, $5::uuid, $6, $7, $8::time, $9::time)
		RETURNING id::text
	`, item.AcademicYear, item.Semester, item.ClassID, item.SubjectID, item.TeacherID,
		item.RoomName, item.DayOfWeek, item.StartTime, item.EndTime).Scan(&item.ID)
	if err != nil {
		return domain.ScheduleItem{}, fmt.Errorf("gagal menyimpan jadwal pelajaran: %w", err)
	}
	return item, nil
}

// ListTeachingDocuments memuat ringkasan perangkat ajar guru.
func (r *Repository) ListTeachingDocuments(ctx context.Context, status string) ([]domain.TeachingDocumentSummary, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, teacher_id::text, subject_id::text, grade_level, academic_year, semester, doc_type, title, status
		FROM teaching_documents
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT 100
	`, status)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat perangkat ajar: %w", err)
	}
	defer rows.Close()

	items := make([]domain.TeachingDocumentSummary, 0)
	for rows.Next() {
		var d domain.TeachingDocumentSummary
		if err := rows.Scan(&d.ID, &d.TeacherID, &d.SubjectID, &d.GradeLevel, &d.AcademicYear, &d.Semester, &d.DocType, &d.Title, &d.Status); err != nil {
			return nil, fmt.Errorf("gagal membaca baris perangkat ajar: %w", err)
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("kesalahan iterasi perangkat ajar: %w", err)
	}
	return items, nil
}

// GetReportCardProgress menghitung progres e-Rapor per kelas.
func (r *Repository) GetReportCardProgress(ctx context.Context, academicYear string, semester int) ([]domain.ReportCardProgress, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT c.id::text, c.name, COUNT(rc.id), COUNT(rc.id) FILTER (WHERE rc.is_published = TRUE)
		FROM classes c
		LEFT JOIN report_cards rc ON rc.class_id = c.id
			AND ($1 = '' OR rc.academic_year = $1)
			AND ($2 = 0 OR rc.semester = $2)
		GROUP BY c.id, c.name
		ORDER BY c.name ASC
	`, academicYear, semester)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat progres e-Rapor: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ReportCardProgress, 0)
	for rows.Next() {
		var p domain.ReportCardProgress
		if err := rows.Scan(&p.ClassID, &p.ClassName, &p.Total, &p.Published); err != nil {
			return nil, fmt.Errorf("gagal membaca baris progres e-Rapor: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("kesalahan iterasi progres e-Rapor: %w", err)
	}
	return items, nil
}

// UpsertAttendance mencatat atau memperbarui presensi harian siswa.
func (r *Repository) UpsertAttendance(ctx context.Context, input domain.AttendanceInput, recordedBy string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var classID string
	if input.ClassID != nil {
		classID = *input.ClassID
	}

	_, err := r.pool.Exec(qCtx, `
		INSERT INTO attendances (student_profile_id, class_id, date, status, source, recorded_by, notes)
		VALUES ($1::uuid, NULLIF($2, '')::uuid, $3::date, $4, 'MANUAL', NULLIF($5, '')::uuid, $6)
		ON CONFLICT (student_profile_id, date) DO UPDATE SET
			status      = EXCLUDED.status,
			recorded_by = EXCLUDED.recorded_by,
			notes       = COALESCE(EXCLUDED.notes, attendances.notes),
			updated_at  = NOW()
	`, input.StudentProfileID, classID, input.Date, input.Status, recordedBy, input.Notes)
	if err != nil {
		return fmt.Errorf("gagal menyimpan presensi siswa: %w", err)
	}
	return nil
}

// ListLeaveRequests memuat daftar pengajuan izin siswa.
func (r *Repository) ListLeaveRequests(ctx context.Context, status string) ([]domain.LeaveRequest, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, start_date::text, end_date::text, reason_type, reason_detail, status
		FROM leave_requests
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT 100
	`, status)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat pengajuan izin: %w", err)
	}
	defer rows.Close()

	items := make([]domain.LeaveRequest, 0)
	for rows.Next() {
		var l domain.LeaveRequest
		if err := rows.Scan(&l.ID, &l.StudentProfileID, &l.StartDate, &l.EndDate, &l.ReasonType, &l.ReasonDetail, &l.Status); err != nil {
			return nil, fmt.Errorf("gagal membaca baris izin: %w", err)
		}
		items = append(items, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("kesalahan iterasi izin: %w", err)
	}
	return items, nil
}

// ListDisciplinePoints memuat catatan poin kedisiplinan siswa.
func (r *Repository) ListDisciplinePoints(ctx context.Context, studentProfileID string) ([]domain.DisciplinePoint, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, point_type, category, points, description, occurred_on::text
		FROM discipline_points
		WHERE ($1 = '' OR student_profile_id = $1::uuid)
		ORDER BY occurred_on DESC, created_at DESC
		LIMIT 100
	`, studentProfileID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat poin kedisiplinan: %w", err)
	}
	defer rows.Close()

	items := make([]domain.DisciplinePoint, 0)
	for rows.Next() {
		var d domain.DisciplinePoint
		if err := rows.Scan(&d.ID, &d.StudentProfileID, &d.PointType, &d.Category, &d.Points, &d.Description, &d.OccurredOn); err != nil {
			return nil, fmt.Errorf("gagal membaca baris poin kedisiplinan: %w", err)
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("kesalahan iterasi poin kedisiplinan: %w", err)
	}
	return items, nil
}

// ListExtracurriculars memuat daftar ekstrakurikuler aktif.
func (r *Repository) ListExtracurriculars(ctx context.Context) ([]domain.ExtracurricularItem, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, name, schedule, is_active
		FROM extracurriculars
		ORDER BY name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar ekstrakurikuler: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ExtracurricularItem, 0)
	for rows.Next() {
		var e domain.ExtracurricularItem
		if err := rows.Scan(&e.ID, &e.Name, &e.Schedule, &e.IsActive); err != nil {
			return nil, fmt.Errorf("gagal membaca baris ekstrakurikuler: %w", err)
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("kesalahan iterasi ekstrakurikuler: %w", err)
	}
	return items, nil
}

// ListCounselingLogs memuat catatan BK sensitif (hanya boleh diakses lewat RBAC BK ketat).
func (r *Repository) ListCounselingLogs(ctx context.Context, studentProfileID string) ([]domain.CounselingLog, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, counselor_id::text, session_date::text,
		       category, risk_level, summary, action_plan, status
		FROM counseling_logs
		WHERE ($1 = '' OR student_profile_id = $1::uuid)
		ORDER BY session_date DESC, created_at DESC
		LIMIT 100
	`, studentProfileID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat log konseling BK: %w", err)
	}
	defer rows.Close()

	items := make([]domain.CounselingLog, 0)
	for rows.Next() {
		var l domain.CounselingLog
		if err := rows.Scan(&l.ID, &l.StudentProfileID, &l.CounselorID, &l.SessionDate,
			&l.Category, &l.RiskLevel, &l.Summary, &l.ActionPlan, &l.Status); err != nil {
			return nil, fmt.Errorf("gagal membaca baris log BK: %w", err)
		}
		items = append(items, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("kesalahan iterasi log BK: %w", err)
	}
	return items, nil
}

// CreateCounselingLog menyimpan catatan sesi BK baru.
func (r *Repository) CreateCounselingLog(ctx context.Context, counselorID string, input domain.CounselingLogInput) (domain.CounselingLog, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var logEntry domain.CounselingLog
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO counseling_logs (student_profile_id, counselor_id, session_date, category, risk_level, summary, action_plan)
		VALUES ($1::uuid, $2::uuid, $3::date, $4, $5, $6, $7)
		RETURNING id::text, student_profile_id::text, counselor_id::text, session_date::text,
		          category, risk_level, summary, action_plan, status
	`, input.StudentProfileID, counselorID, input.SessionDate, input.Category, input.RiskLevel,
		input.Summary, input.ActionPlan).Scan(
		&logEntry.ID, &logEntry.StudentProfileID, &logEntry.CounselorID, &logEntry.SessionDate,
		&logEntry.Category, &logEntry.RiskLevel, &logEntry.Summary, &logEntry.ActionPlan, &logEntry.Status,
	)
	if err != nil {
		return domain.CounselingLog{}, fmt.Errorf("gagal menyimpan log konseling BK: %w", err)
	}
	return logEntry, nil
}
