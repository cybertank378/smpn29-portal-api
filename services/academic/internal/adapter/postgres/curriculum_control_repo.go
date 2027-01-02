package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// JournalComplianceRow merepresentasikan rekap kepatuhan pengisian jurnal mengajar per guru.
type JournalComplianceRow struct {
	TeacherID         string  `json:"teacherId"`
	TeacherName       string  `json:"teacherName"`
	ExpectedSchedules int64   `json:"expectedSchedules"`
	FilledJournals    int64   `json:"filledJournals"`
	CompliancePercent float64 `json:"compliancePercent"`
}

// CurriculumOverview merangkum metrik utama dashboard Wakasek Kurikulum.
type CurriculumOverview struct {
	TotalSchedules              int64   `json:"totalSchedules"`
	TeachingDocsPending         int64   `json:"teachingDocsPending"`
	TeachingDocsApproved        int64   `json:"teachingDocsApproved"`
	ReportCardsPublishedPercent float64 `json:"reportCardsPublishedPercent"`
	TeacherAbsencesToday        int64   `json:"teacherAbsencesToday"`
}

// PublishReportCards mempublikasikan e-Rapor secara massal untuk tahun ajaran, semester, dan opsional 1 kelas.
func (r *Repository) PublishReportCards(ctx context.Context, academicYear string, semester int, classID string) (int64, error) {
	if r.pool == nil {
		return 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE report_cards
		SET is_published = TRUE, updated_at = NOW()
		WHERE academic_year = $1
		  AND semester = $2
		  AND ($3 = '' OR class_id::text = $3)
		  AND is_published = FALSE
	`, strings.TrimSpace(academicYear), semester, strings.TrimSpace(classID))
	if err != nil {
		return 0, fmt.Errorf("gagal mempublikasikan e-Rapor secara massal: %w", err)
	}
	return tag.RowsAffected(), nil
}

// GetJournalCompliance membandingkan jumlah jadwal mengajar vs jumlah jurnal mengajar yang diisi per guru.
func (r *Repository) GetJournalCompliance(ctx context.Context, dateFrom, dateTo, teacherID string) ([]JournalComplianceRow, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT s.teacher_id::text, u.full_name,
		       COUNT(DISTINCT s.id) AS expected_schedules,
		       COUNT(DISTINCT lj.id) AS filled_journals
		FROM schedules s
		INNER JOIN users u ON u.id = s.teacher_id
		LEFT JOIN lesson_journals lj
		  ON lj.schedule_id = s.id
		 AND lj.teacher_id = s.teacher_id
		 AND ($1 = '' OR lj.lesson_date >= $1::date)
		 AND ($2 = '' OR lj.lesson_date <= $2::date)
		WHERE ($3 = '' OR s.teacher_id::text = $3)
		GROUP BY s.teacher_id, u.full_name
		ORDER BY u.full_name ASC
	`, strings.TrimSpace(dateFrom), strings.TrimSpace(dateTo), strings.TrimSpace(teacherID))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat kepatuhan jurnal mengajar: %w", err)
	}
	defer rows.Close()

	items := make([]JournalComplianceRow, 0)
	for rows.Next() {
		var row JournalComplianceRow
		if scanErr := rows.Scan(&row.TeacherID, &row.TeacherName, &row.ExpectedSchedules, &row.FilledJournals); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai kepatuhan jurnal mengajar: %w", scanErr)
		}
		if row.ExpectedSchedules > 0 {
			pct := float64(row.FilledJournals) / float64(row.ExpectedSchedules) * 100
			if pct > 100 {
				pct = 100
			}
			row.CompliancePercent = pct
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

// GetCurriculumOverview mengembalikan ringkasan dashboard Wakasek Kurikulum.
func (r *Repository) GetCurriculumOverview(ctx context.Context) (CurriculumOverview, error) {
	if r.pool == nil {
		return CurriculumOverview{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var ov CurriculumOverview
	var totalRC, pubRC int64
	err := r.pool.QueryRow(qCtx, `
		SELECT
			(SELECT COUNT(*) FROM schedules),
			(SELECT COUNT(*) FROM teaching_documents WHERE status = 'SUBMITTED'),
			(SELECT COUNT(*) FROM teaching_documents WHERE status = 'APPROVED'),
			(SELECT COUNT(*) FROM report_cards),
			(SELECT COUNT(*) FROM report_cards WHERE is_published = TRUE),
			(SELECT COUNT(*) FROM teacher_absences WHERE absence_date = CURRENT_DATE)
	`).Scan(
		&ov.TotalSchedules,
		&ov.TeachingDocsPending,
		&ov.TeachingDocsApproved,
		&totalRC,
		&pubRC,
		&ov.TeacherAbsencesToday,
	)
	if err != nil {
		return CurriculumOverview{}, fmt.Errorf("gagal memuat ringkasan kurikulum: %w", err)
	}
	if totalRC > 0 {
		ov.ReportCardsPublishedPercent = float64(pubRC) / float64(totalRC) * 100
	}
	return ov, nil
}
