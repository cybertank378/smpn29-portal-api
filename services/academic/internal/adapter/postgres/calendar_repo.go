package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// CalendarEvent merepresentasikan satu agenda kalender akademik / hari libur.
type CalendarEvent struct {
	ID           string    `json:"id"`
	AcademicYear string    `json:"academicYear"`
	Title        string    `json:"title"`
	Description  *string   `json:"description,omitempty"`
	Category     string    `json:"category"` // HOLIDAY | EXAM | SCHOOL_EVENT | REPORT_CARD
	StartDate    string    `json:"startDate"`
	EndDate      string    `json:"endDate"`
	IsSchoolDay  bool      `json:"isSchoolDay"`
	CreatedBy    *string   `json:"createdBy,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// ListCalendarEvents memuat daftar agenda kalender dengan filter opsional.
func (r *Repository) ListCalendarEvents(ctx context.Context, academicYear string, year, month int, category string) ([]CalendarEvent, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, academic_year, title, description, category,
		       start_date::text, end_date::text, is_school_day, created_by::text, created_at
		FROM academic_calendar_events
		WHERE ($1 = '' OR academic_year = $1)
		  AND ($2 = 0 OR EXTRACT(YEAR FROM start_date)::int = $2 OR EXTRACT(YEAR FROM end_date)::int = $2)
		  AND ($3 = 0 OR EXTRACT(MONTH FROM start_date)::int = $3 OR EXTRACT(MONTH FROM end_date)::int = $3)
		  AND ($4 = '' OR category = $4)
		ORDER BY start_date ASC, title ASC
	`, strings.TrimSpace(academicYear), year, month, strings.ToUpper(strings.TrimSpace(category)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat kalender akademik: %w", err)
	}
	defer rows.Close()

	items := make([]CalendarEvent, 0)
	for rows.Next() {
		var ev CalendarEvent
		if scanErr := rows.Scan(
			&ev.ID, &ev.AcademicYear, &ev.Title, &ev.Description, &ev.Category,
			&ev.StartDate, &ev.EndDate, &ev.IsSchoolDay, &ev.CreatedBy, &ev.CreatedAt,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai agenda kalender: %w", scanErr)
		}
		items = append(items, ev)
	}
	return items, rows.Err()
}

// CreateCalendarEvent menyimpan agenda kalender akademik baru.
func (r *Repository) CreateCalendarEvent(ctx context.Context, createdBy string, input CalendarEvent) (CalendarEvent, error) {
	if r.pool == nil {
		return CalendarEvent{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var ev CalendarEvent
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO academic_calendar_events (academic_year, title, description, category, start_date, end_date, is_school_day, created_by)
		VALUES ($1, $2, $3, $4, $5::date, $6::date, $7, NULLIF($8, '')::uuid)
		RETURNING id::text, academic_year, title, description, category,
		          start_date::text, end_date::text, is_school_day, created_by::text, created_at
	`, strings.TrimSpace(input.AcademicYear), strings.TrimSpace(input.Title), input.Description,
		strings.ToUpper(strings.TrimSpace(input.Category)), input.StartDate, input.EndDate, input.IsSchoolDay, createdBy).
		Scan(&ev.ID, &ev.AcademicYear, &ev.Title, &ev.Description, &ev.Category,
			&ev.StartDate, &ev.EndDate, &ev.IsSchoolDay, &ev.CreatedBy, &ev.CreatedAt)
	if err != nil {
		return CalendarEvent{}, fmt.Errorf("gagal menyimpan agenda kalender: %w", err)
	}
	return ev, nil
}

// UpdateCalendarEvent memperbarui agenda kalender akademik.
func (r *Repository) UpdateCalendarEvent(ctx context.Context, id string, input CalendarEvent) (CalendarEvent, error) {
	if r.pool == nil {
		return CalendarEvent{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var ev CalendarEvent
	err := r.pool.QueryRow(qCtx, `
		UPDATE academic_calendar_events
		SET academic_year = $2, title = $3, description = $4, category = $5,
		    start_date = $6::date, end_date = $7::date, is_school_day = $8
		WHERE id = $1::uuid
		RETURNING id::text, academic_year, title, description, category,
		          start_date::text, end_date::text, is_school_day, created_by::text, created_at
	`, id, strings.TrimSpace(input.AcademicYear), strings.TrimSpace(input.Title), input.Description,
		strings.ToUpper(strings.TrimSpace(input.Category)), input.StartDate, input.EndDate, input.IsSchoolDay).
		Scan(&ev.ID, &ev.AcademicYear, &ev.Title, &ev.Description, &ev.Category,
			&ev.StartDate, &ev.EndDate, &ev.IsSchoolDay, &ev.CreatedBy, &ev.CreatedAt)
	if err != nil {
		return CalendarEvent{}, fmt.Errorf("gagal memperbarui agenda kalender: %w", err)
	}
	return ev, nil
}

// DeleteCalendarEvent menghapus agenda kalender akademik.
func (r *Repository) DeleteCalendarEvent(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM academic_calendar_events WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus agenda kalender: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New("agenda kalender tidak ditemukan")
	}
	return nil
}
