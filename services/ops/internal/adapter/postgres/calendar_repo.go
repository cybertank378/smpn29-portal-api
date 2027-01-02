package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// PublicCalendarEvent merepresentasikan agenda kalender akademik / hari libur untuk portal publik.
type PublicCalendarEvent struct {
	ID           string  `json:"id"`
	AcademicYear string  `json:"academicYear"`
	Title        string  `json:"title"`
	Description  *string `json:"description,omitempty"`
	Category     string  `json:"category"`
	StartDate    string  `json:"startDate"`
	EndDate      string  `json:"endDate"`
	IsSchoolDay  bool    `json:"isSchoolDay"`
}

// ListPublicCalendarEvents memuat agenda kalender publik dari academic_calendar_events.
func (r *Repository) ListPublicCalendarEvents(ctx context.Context, academicYear string, year, month int, category string) ([]PublicCalendarEvent, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, academic_year, title, description, category,
		       start_date::text, end_date::text, is_school_day
		FROM academic_calendar_events
		WHERE ($1 = '' OR academic_year = $1)
		  AND ($2 = 0 OR EXTRACT(YEAR FROM start_date)::int = $2 OR EXTRACT(YEAR FROM end_date)::int = $2)
		  AND ($3 = 0 OR EXTRACT(MONTH FROM start_date)::int = $3 OR EXTRACT(MONTH FROM end_date)::int = $3)
		  AND ($4 = '' OR category = $4)
		ORDER BY start_date ASC, title ASC
	`, strings.TrimSpace(academicYear), year, month, strings.ToUpper(strings.TrimSpace(category)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat kalender publik: %w", err)
	}
	defer rows.Close()

	items := make([]PublicCalendarEvent, 0)
	for rows.Next() {
		var ev PublicCalendarEvent
		if scanErr := rows.Scan(
			&ev.ID, &ev.AcademicYear, &ev.Title, &ev.Description, &ev.Category,
			&ev.StartDate, &ev.EndDate, &ev.IsSchoolDay,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai agenda kalender publik: %w", scanErr)
		}
		items = append(items, ev)
	}
	return items, rows.Err()
}
