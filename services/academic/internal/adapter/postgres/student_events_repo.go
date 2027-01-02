package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

var ErrStudentEventNotFound = errors.New("kegiatan kesiswaan tidak ditemukan")

// StudentEvent merepresentasikan kegiatan kesiswaan (OSIS/MPK, LDKS, Class Meeting, Upacara).
type StudentEvent struct {
	ID              string  `json:"id"`
	Title           string  `json:"title"`
	Organizer       string  `json:"organizer"`
	EventDate       string  `json:"eventDate"`
	EndDate         *string `json:"endDate,omitempty"`
	Location        *string `json:"location,omitempty"`
	BudgetEstimate  int64   `json:"budgetEstimate"`
	ProposalFileKey *string `json:"proposalFileKey,omitempty"`
	Status          string  `json:"status"`
	CreatedBy       *string `json:"createdBy,omitempty"`
}

// StudentAffairsOverview merangkum metrik utama dashboard Wakasek Kesiswaan.
type StudentAffairsOverview struct {
	AttendanceToday           domain.AttendanceSummary `json:"attendanceToday"`
	PendingLeaveRequests      int64                    `json:"pendingLeaveRequests"`
	ActiveWatchlistStudents   int64                    `json:"activeWatchlistStudents"`
	OpenCounselingReferrals   int64                    `json:"openCounselingReferrals"`
	TotalAchievementsThisYear int64                    `json:"totalAchievementsThisYear"`
	UpcomingEventsCount       int64                    `json:"upcomingEventsCount"`
}

// ListStudentEvents memuat daftar kegiatan kesiswaan dengan filter opsional.
func (r *Repository) ListStudentEvents(ctx context.Context, organizer, status string) ([]StudentEvent, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, title, organizer, event_date::text, end_date::text, location,
		       budget_estimate, proposal_file_key, status, created_by::text
		FROM student_events
		WHERE ($1 = '' OR organizer = $1)
		  AND ($2 = '' OR status = $2)
		ORDER BY event_date DESC, created_at DESC
	`, strings.ToUpper(strings.TrimSpace(organizer)), strings.ToUpper(strings.TrimSpace(status)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat kegiatan kesiswaan: %w", err)
	}
	defer rows.Close()

	items := make([]StudentEvent, 0)
	for rows.Next() {
		var ev StudentEvent
		if scanErr := rows.Scan(&ev.ID, &ev.Title, &ev.Organizer, &ev.EventDate, &ev.EndDate, &ev.Location,
			&ev.BudgetEstimate, &ev.ProposalFileKey, &ev.Status, &ev.CreatedBy); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai kegiatan kesiswaan: %w", scanErr)
		}
		items = append(items, ev)
	}
	return items, rows.Err()
}

// CreateStudentEvent menambahkan kegiatan kesiswaan baru.
func (r *Repository) CreateStudentEvent(ctx context.Context, createdBy string, in StudentEvent) (StudentEvent, error) {
	if r.pool == nil {
		return StudentEvent{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	if in.Status == "" {
		in.Status = "PROPOSED"
	}
	in.CreatedBy = &createdBy
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO student_events (title, organizer, event_date, end_date, location, budget_estimate, proposal_file_key, status, created_by)
		VALUES ($1, $2, $3::date, NULLIF($4, '')::date, $5, $6, $7, $8, $9::uuid)
		RETURNING id::text
	`, in.Title, in.Organizer, in.EventDate, derefStr(in.EndDate), in.Location, in.BudgetEstimate, in.ProposalFileKey, in.Status, createdBy).Scan(&in.ID)
	if err != nil {
		return StudentEvent{}, fmt.Errorf("gagal menyimpan kegiatan kesiswaan: %w", err)
	}
	return in, nil
}

// UpdateStudentEvent memperbarui data/status kegiatan kesiswaan.
func (r *Repository) UpdateStudentEvent(ctx context.Context, id string, in StudentEvent) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE student_events
		SET title = COALESCE(NULLIF($1, ''), title),
		    organizer = COALESCE(NULLIF($2, ''), organizer),
		    event_date = COALESCE(NULLIF($3, '')::date, event_date),
		    end_date = COALESCE(NULLIF($4, '')::date, end_date),
		    location = COALESCE($5, location),
		    budget_estimate = CASE WHEN $6 >= 0 THEN $6 ELSE budget_estimate END,
		    proposal_file_key = COALESCE($7, proposal_file_key),
		    status = COALESCE(NULLIF($8, ''), status)
		WHERE id = $9::uuid
	`, in.Title, in.Organizer, in.EventDate, derefStr(in.EndDate), in.Location, in.BudgetEstimate, in.ProposalFileKey, in.Status, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui kegiatan kesiswaan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrStudentEventNotFound
	}
	return nil
}

// DeleteStudentEvent menghapus satu kegiatan kesiswaan.
func (r *Repository) DeleteStudentEvent(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM student_events WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus kegiatan kesiswaan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrStudentEventNotFound
	}
	return nil
}

// GetStudentAffairsOverview memuat ringkasan dashboard Wakasek Kesiswaan.
func (r *Repository) GetStudentAffairsOverview(ctx context.Context, today string) (StudentAffairsOverview, error) {
	if r.pool == nil {
		return StudentAffairsOverview{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	att, err := r.GetAttendanceSummary(ctx, today)
	if err != nil {
		return StudentAffairsOverview{}, err
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	ov := StudentAffairsOverview{AttendanceToday: att}
	err = r.pool.QueryRow(qCtx, `
		SELECT
			(SELECT COUNT(*) FROM leave_requests WHERE status = 'PENDING'),
			(SELECT COUNT(*) FROM (
				SELECT student_profile_id
				FROM discipline_points
				WHERE point_type = 'VIOLATION'
				GROUP BY student_profile_id
				HAVING SUM(points) >= 50
			) w),
			(SELECT COUNT(*) FROM counseling_referrals WHERE status = 'OPEN'),
			(SELECT COUNT(*) FROM student_achievements WHERE EXTRACT(YEAR FROM achieved_on) = EXTRACT(YEAR FROM CURRENT_DATE)),
			(SELECT COUNT(*) FROM student_events WHERE event_date >= CURRENT_DATE AND status IN ('PROPOSED', 'APPROVED', 'ONGOING'))
	`).Scan(
		&ov.PendingLeaveRequests,
		&ov.ActiveWatchlistStudents,
		&ov.OpenCounselingReferrals,
		&ov.TotalAchievementsThisYear,
		&ov.UpcomingEventsCount,
	)
	if err != nil {
		return StudentAffairsOverview{}, fmt.Errorf("gagal memuat ringkasan kesiswaan: %w", err)
	}
	return ov, nil
}
