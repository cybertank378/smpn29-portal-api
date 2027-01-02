package postgres

import (
	"context"
	"fmt"

	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// ListAtRiskStudents mengembalikan daftar rujukan siswa berisiko untuk Guru BK.
func (r *Repository) ListAtRiskStudents(ctx context.Context) ([]domain.EWSAlert, error) {
	return r.ListEWSAlerts(ctx)
}

// VerifyTeachingDocument memperbarui status verifikasi perangkat ajar guru.
func (r *Repository) VerifyTeachingDocument(ctx context.Context, id, reviewerID, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	_, err := r.pool.Exec(qCtx, `
		UPDATE teaching_documents
		SET status = $1, reviewed_by = $2::uuid, reviewed_at = NOW(), updated_at = NOW()
		WHERE id = $3::uuid
	`, status, reviewerID, id)
	if err != nil {
		return fmt.Errorf("gagal memverifikasi perangkat ajar: %w", err)
	}
	return nil
}

// GetAttendanceSummary merangkum presensi harian pada tanggal tertentu.
func (r *Repository) GetAttendanceSummary(ctx context.Context, date string) (domain.AttendanceSummary, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	s := domain.AttendanceSummary{Date: date}
	err := r.pool.QueryRow(qCtx, `
		SELECT
			COUNT(*) FILTER (WHERE status = 'PRESENT'),
			COUNT(*) FILTER (WHERE status = 'LATE'),
			COUNT(*) FILTER (WHERE status = 'SICK'),
			COUNT(*) FILTER (WHERE status = 'PERMISSION'),
			COUNT(*) FILTER (WHERE status = 'ABSENT')
		FROM attendances
		WHERE date = $1::date
	`, date).Scan(&s.Present, &s.Late, &s.Sick, &s.Permission, &s.Absent)
	if err != nil {
		return domain.AttendanceSummary{}, fmt.Errorf("gagal memuat ringkasan presensi: %w", err)
	}
	return s, nil
}

// CreateDisciplinePoint mencatat poin pelanggaran atau prestasi baru.
func (r *Repository) CreateDisciplinePoint(ctx context.Context, recordedBy string, input domain.DisciplinePoint) (domain.DisciplinePoint, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	err := r.pool.QueryRow(qCtx, `
		INSERT INTO discipline_points (student_profile_id, point_type, category, points, description, occurred_on, recorded_by)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::date, $7::uuid)
		RETURNING id::text
	`, input.StudentProfileID, input.PointType, input.Category, input.Points, input.Description, input.OccurredOn, recordedBy).Scan(&input.ID)
	if err != nil {
		return domain.DisciplinePoint{}, fmt.Errorf("gagal menyimpan poin kedisiplinan: %w", err)
	}
	return input, nil
}

// CreateExtracurricular menambahkan ekstrakurikuler/OSIS baru.
func (r *Repository) CreateExtracurricular(ctx context.Context, item domain.ExtracurricularItem) (domain.ExtracurricularItem, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	err := r.pool.QueryRow(qCtx, `
		INSERT INTO extracurriculars (name, schedule, is_active)
		VALUES ($1, $2, TRUE)
		RETURNING id::text, is_active
	`, item.Name, item.Schedule).Scan(&item.ID, &item.IsActive)
	if err != nil {
		return domain.ExtracurricularItem{}, fmt.Errorf("gagal menyimpan ekstrakurikuler: %w", err)
	}
	return item, nil
}

// AddExtracurricularMember mendaftarkan siswa ke ekstrakurikuler.
func (r *Repository) AddExtracurricularMember(ctx context.Context, extraID, studentProfileID, academicYear, role string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	_, err := r.pool.Exec(qCtx, `
		INSERT INTO extracurricular_members (extracurricular_id, student_profile_id, academic_year, member_role)
		VALUES ($1::uuid, $2::uuid, $3, $4)
		ON CONFLICT (extracurricular_id, student_profile_id, academic_year) DO UPDATE SET member_role = EXCLUDED.member_role
	`, extraID, studentProfileID, academicYear, role)
	if err != nil {
		return fmt.Errorf("gagal menambahkan anggota ekstrakurikuler: %w", err)
	}
	return nil
}

// ListTeacherSchedulesToday memuat jadwal mengajar guru hari ini.
func (r *Repository) ListTeacherSchedulesToday(ctx context.Context, teacherID string, dayOfWeek int) ([]domain.ScheduleItem, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, academic_year, semester, class_id::text, subject_id::text, teacher_id::text,
		       room_name, day_of_week, start_time::text, end_time::text
		FROM schedules
		WHERE teacher_id = $1::uuid AND day_of_week = $2
		ORDER BY start_time ASC
	`, teacherID, dayOfWeek)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat jadwal guru hari ini: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ScheduleItem, 0)
	for rows.Next() {
		var it domain.ScheduleItem
		if err := rows.Scan(&it.ID, &it.AcademicYear, &it.Semester, &it.ClassID, &it.SubjectID, &it.TeacherID,
			&it.RoomName, &it.DayOfWeek, &it.StartTime, &it.EndTime); err != nil {
			return nil, fmt.Errorf("gagal membaca jadwal guru: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ListJournals memuat jurnal mengajar milik guru.
func (r *Repository) ListJournals(ctx context.Context, teacherID string) ([]domain.LessonJournal, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, schedule_id::text, teacher_id::text, lesson_date::text, topic, notes, absent_count
		FROM lesson_journals
		WHERE teacher_id = $1::uuid
		ORDER BY lesson_date DESC
		LIMIT 100
	`, teacherID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat jurnal mengajar: %w", err)
	}
	defer rows.Close()

	items := make([]domain.LessonJournal, 0)
	for rows.Next() {
		var j domain.LessonJournal
		if err := rows.Scan(&j.ID, &j.ScheduleID, &j.TeacherID, &j.LessonDate, &j.Topic, &j.Notes, &j.AbsentCount); err != nil {
			return nil, fmt.Errorf("gagal membaca jurnal mengajar: %w", err)
		}
		items = append(items, j)
	}
	return items, rows.Err()
}

// CreateJournal menyimpan jurnal mengajar baru.
func (r *Repository) CreateJournal(ctx context.Context, teacherID string, journal domain.LessonJournal) (domain.LessonJournal, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	journal.TeacherID = teacherID
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO lesson_journals (schedule_id, teacher_id, lesson_date, topic, notes, absent_count)
		VALUES ($1::uuid, $2::uuid, $3::date, $4, $5, $6)
		RETURNING id::text
	`, journal.ScheduleID, teacherID, journal.LessonDate, journal.Topic, journal.Notes, journal.AbsentCount).Scan(&journal.ID)
	if err != nil {
		return domain.LessonJournal{}, fmt.Errorf("gagal menyimpan jurnal mengajar: %w", err)
	}
	return journal, nil
}

// ListHomeroomStudents memuat daftar siswa dalam rombel scope_class_id Wali Kelas.
func (r *Repository) ListHomeroomStudents(ctx context.Context, classID string) ([]domain.HomeroomStudent, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT sp.id::text, sp.nis, u.full_name, sp.gender, sp.current_class_id::text, sp.status
		FROM student_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		WHERE sp.current_class_id = $1::uuid
		ORDER BY u.full_name ASC
	`, classID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar siswa rombel: %w", err)
	}
	defer rows.Close()

	items := make([]domain.HomeroomStudent, 0)
	for rows.Next() {
		var s domain.HomeroomStudent
		if err := rows.Scan(&s.ID, &s.NIS, &s.FullName, &s.Gender, &s.ClassID, &s.Status); err != nil {
			return nil, fmt.Errorf("gagal membaca siswa rombel: %w", err)
		}
		items = append(items, s)
	}
	return items, rows.Err()
}

// ListHomeroomLeaveRequests memuat pengajuan izin siswa pada rombel Wali Kelas.
func (r *Repository) ListHomeroomLeaveRequests(ctx context.Context, classID, status string) ([]domain.LeaveRequest, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT lr.id::text, lr.student_profile_id::text, lr.start_date::text, lr.end_date::text,
		       lr.reason_type, lr.reason_detail, lr.status
		FROM leave_requests lr
		INNER JOIN student_profiles sp ON sp.id = lr.student_profile_id
		WHERE sp.current_class_id = $1::uuid
		  AND ($2 = '' OR lr.status = $2)
		ORDER BY lr.created_at DESC
	`, classID, status)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat izin siswa rombel: %w", err)
	}
	defer rows.Close()

	items := make([]domain.LeaveRequest, 0)
	for rows.Next() {
		var l domain.LeaveRequest
		if err := rows.Scan(&l.ID, &l.StudentProfileID, &l.StartDate, &l.EndDate, &l.ReasonType, &l.ReasonDetail, &l.Status); err != nil {
			return nil, fmt.Errorf("gagal membaca baris izin rombel: %w", err)
		}
		items = append(items, l)
	}
	return items, rows.Err()
}

// ReviewLeaveRequest memvalidasi pengajuan izin hanya jika siswa berada dalam rombel classID.
func (r *Repository) ReviewLeaveRequest(ctx context.Context, id, classID, reviewerID, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE leave_requests lr
		SET status = $1, reviewed_by = $2::uuid, reviewed_at = NOW(), updated_at = NOW()
		FROM student_profiles sp
		WHERE lr.id = $3::uuid
		  AND lr.student_profile_id = sp.id
		  AND sp.current_class_id = $4::uuid
	`, status, reviewerID, id, classID)
	if err != nil {
		return fmt.Errorf("gagal memvalidasi izin siswa: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("pengajuan izin tidak ditemukan pada rombel ini")
	}
	return nil
}

// GetStudentOverviewByUserID memuat ringkasan harian untuk dashboard Siswa.
func (r *Repository) GetStudentOverviewByUserID(ctx context.Context, userID string, dayOfWeek int) (domain.StudentOverview, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var studentProfileID string
	if err := r.pool.QueryRow(qCtx, `SELECT id::text FROM student_profiles WHERE user_id = $1::uuid`, userID).Scan(&studentProfileID); err != nil {
		return domain.StudentOverview{}, fmt.Errorf("profil siswa tidak ditemukan: %w", err)
	}
	return r.GetChildOverview(qCtx, studentProfileID, dayOfWeek)
}

// ListStudentReportCards memuat daftar e-Rapor milik siswa.
func (r *Repository) ListStudentReportCards(ctx context.Context, userID string) ([]domain.ReportCardItem, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT rc.id::text, rc.academic_year, rc.semester, rc.is_published
		FROM report_cards rc
		INNER JOIN student_profiles sp ON sp.id = rc.student_profile_id
		WHERE sp.user_id = $1::uuid AND rc.is_published = TRUE
		ORDER BY rc.academic_year DESC, rc.semester DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar e-Rapor siswa: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ReportCardItem, 0)
	for rows.Next() {
		var it domain.ReportCardItem
		if err := rows.Scan(&it.ID, &it.AcademicYear, &it.Semester, &it.IsPublished); err != nil {
			return nil, fmt.Errorf("gagal membaca baris e-Rapor: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ListParentChildren memuat daftar anak yang tertaut ke akun Orang Tua.
func (r *Repository) ListParentChildren(ctx context.Context, parentUserID string) ([]domain.ChildSummary, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT sp.id::text, u.full_name, sp.nis, c.name, psl.relationship
		FROM parent_student_links psl
		INNER JOIN student_profiles sp ON sp.id = psl.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		LEFT JOIN classes c ON c.id = sp.current_class_id
		WHERE psl.parent_user_id = $1::uuid
		ORDER BY psl.is_primary DESC, u.full_name ASC
	`, parentUserID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar anak: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ChildSummary, 0)
	for rows.Next() {
		var ch domain.ChildSummary
		if err := rows.Scan(&ch.StudentProfileID, &ch.FullName, &ch.NIS, &ch.ClassName, &ch.Relationship); err != nil {
			return nil, fmt.Errorf("gagal membaca data anak: %w", err)
		}
		items = append(items, ch)
	}
	return items, rows.Err()
}

// IsParentOfStudent memverifikasi relasi kepemilikan di parent_student_links.
func (r *Repository) IsParentOfStudent(ctx context.Context, parentUserID, studentProfileID string) (bool, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var ok bool
	err := r.pool.QueryRow(qCtx, `
		SELECT EXISTS (
			SELECT 1 FROM parent_student_links
			WHERE parent_user_id = $1::uuid AND student_profile_id = $2::uuid
		)
	`, parentUserID, studentProfileID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("gagal memverifikasi relasi orang tua-anak: %w", err)
	}
	return ok, nil
}

// GetChildOverview memuat ringkasan jadwal, presensi hari ini, dan poin untuk satu siswa.
func (r *Repository) GetChildOverview(ctx context.Context, studentProfileID string, dayOfWeek int) (domain.StudentOverview, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	ov := domain.StudentOverview{
		StudentProfileID: studentProfileID,
		TodaySchedules:   make([]domain.ScheduleItem, 0),
	}

	var classID string
	if err := r.pool.QueryRow(qCtx, `SELECT COALESCE(current_class_id::text, '') FROM student_profiles WHERE id = $1::uuid`, studentProfileID).Scan(&classID); err != nil && err.Error() != "no rows in result set" {
		return domain.StudentOverview{}, fmt.Errorf("gagal memuat kelas siswa: %w", err)
	}
	if classID != "" {
		rows, err := r.pool.Query(qCtx, `
			SELECT id::text, academic_year, semester, class_id::text, subject_id::text, teacher_id::text,
			       room_name, day_of_week, start_time::text, end_time::text
			FROM schedules
			WHERE class_id = $1::uuid AND day_of_week = $2
			ORDER BY start_time ASC
		`, classID, dayOfWeek)
		if err == nil {
			for rows.Next() {
				var s domain.ScheduleItem
				if scanErr := rows.Scan(&s.ID, &s.AcademicYear, &s.Semester, &s.ClassID, &s.SubjectID, &s.TeacherID,
					&s.RoomName, &s.DayOfWeek, &s.StartTime, &s.EndTime); scanErr == nil {
					ov.TodaySchedules = append(ov.TodaySchedules, s)
				}
			}
			rows.Close()
		}
	}

	var status string
	if err := r.pool.QueryRow(qCtx, `
		SELECT status FROM attendances WHERE student_profile_id = $1::uuid AND date = CURRENT_DATE
	`, studentProfileID).Scan(&status); err == nil {
		ov.TodayAttendance = &status
	}

	if err := r.pool.QueryRow(qCtx, `
		SELECT
			COALESCE(SUM(points) FILTER (WHERE point_type = 'VIOLATION'), 0),
			COALESCE(SUM(points) FILTER (WHERE point_type = 'MERIT'), 0)
		FROM discipline_points
		WHERE student_profile_id = $1::uuid
	`, studentProfileID).Scan(&ov.ViolationPoints, &ov.MeritPoints); err != nil {
		return domain.StudentOverview{}, fmt.Errorf("gagal memuat poin siswa: %w", err)
	}
	return ov, nil
}

// CreateLeaveRequest menyimpan pengajuan izin online dari Orang Tua (termasuk lampiran opsional).
func (r *Repository) CreateLeaveRequest(ctx context.Context, parentUserID string, input domain.CreateLeaveRequestInput) (domain.LeaveRequest, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var lr domain.LeaveRequest
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO leave_requests (student_profile_id, requested_by, start_date, end_date, reason_type, reason_detail, attachment_key)
		VALUES ($1::uuid, $2::uuid, $3::date, $4::date, $5, $6, NULLIF($7, ''))
		RETURNING id::text, student_profile_id::text, start_date::text, end_date::text, reason_type, reason_detail, attachment_key, status
	`, input.StudentProfileID, parentUserID, input.StartDate, input.EndDate, input.ReasonType, input.ReasonDetail, derefStr(input.AttachmentFileKey)).Scan(
		&lr.ID, &lr.StudentProfileID, &lr.StartDate, &lr.EndDate, &lr.ReasonType, &lr.ReasonDetail, &lr.AttachmentFileKey, &lr.Status,
	)
	if err != nil {
		return domain.LeaveRequest{}, fmt.Errorf("gagal menyimpan pengajuan izin online: %w", err)
	}
	return lr, nil
}
