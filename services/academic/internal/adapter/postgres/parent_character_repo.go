package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// ChildExtracurricular merepresentasikan ekstrakurikuler yang diikuti anak beserta jadwal & perannya.
type ChildExtracurricular struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Schedule     *string `json:"schedule,omitempty"`
	AcademicYear string  `json:"academicYear"`
	Role         string  `json:"role"`
}

// ChildEWSStatus adalah status ringkas peringatan dini anak untuk Orang Tua.
// TIDAK pernah memuat isi tabel counseling_logs (catatan konseling privat BK).
type ChildEWSStatus struct {
	StudentProfileID string               `json:"studentProfileId"`
	RiskLevel        string               `json:"riskLevel"`
	AbsentDays30d    int64                `json:"absentDays30d"`
	ViolationPoints  int64                `json:"violationPoints"`
	Referrals        []CounselingReferral `json:"referrals"`
}

// ListChildDisciplinePoints memuat poin pelanggaran & apresiasi anak beserta total akumulasi.
func (r *Repository) ListChildDisciplinePoints(ctx context.Context, studentProfileID string) ([]domain.DisciplinePoint, int64, int64, error) {
	if r.pool == nil {
		return nil, 0, 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, point_type, category, points, description, occurred_on::text
		FROM discipline_points
		WHERE student_profile_id = $1::uuid
		ORDER BY occurred_on DESC, created_at DESC
	`, studentProfileID)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("gagal memuat poin kedisiplinan anak: %w", err)
	}
	defer rows.Close()

	items := make([]domain.DisciplinePoint, 0)
	var meritTotal, violationTotal int64
	for rows.Next() {
		var dp domain.DisciplinePoint
		if scanErr := rows.Scan(&dp.ID, &dp.StudentProfileID, &dp.PointType, &dp.Category, &dp.Points, &dp.Description, &dp.OccurredOn); scanErr != nil {
			return nil, 0, 0, fmt.Errorf("gagal memindai poin kedisiplinan anak: %w", scanErr)
		}
		if dp.PointType == "MERIT" {
			meritTotal += int64(dp.Points)
		} else {
			violationTotal += int64(dp.Points)
		}
		items = append(items, dp)
	}
	return items, meritTotal, violationTotal, rows.Err()
}

// ListChildAchievements memuat prestasi/lomba yang diraih anak.
func (r *Repository) ListChildAchievements(ctx context.Context, studentProfileID string) ([]StudentAchievement, error) {
	return r.ListAchievements(ctx, studentProfileID)
}

// ListChildExtracurriculars memuat daftar ekstrakurikuler yang diikuti anak beserta jadwal dan perannya.
func (r *Repository) ListChildExtracurriculars(ctx context.Context, studentProfileID string) ([]ChildExtracurricular, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT e.id::text, e.name, e.schedule, em.academic_year, em.member_role
		FROM extracurricular_members em
		INNER JOIN extracurriculars e ON e.id = em.extracurricular_id
		WHERE em.student_profile_id = $1::uuid
		ORDER BY em.academic_year DESC, e.name ASC
	`, studentProfileID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat ekstrakurikuler anak: %w", err)
	}
	defer rows.Close()

	items := make([]ChildExtracurricular, 0)
	for rows.Next() {
		var item ChildExtracurricular
		if scanErr := rows.Scan(&item.ID, &item.Name, &item.Schedule, &item.AcademicYear, &item.Role); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai ekstrakurikuler anak: %w", scanErr)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// GetChildEWSStatus menghitung status ringkas EWS anak & rujukan tanpa membaca counseling_logs.
func (r *Repository) GetChildEWSStatus(ctx context.Context, studentProfileID string) (ChildEWSStatus, error) {
	if r.pool == nil {
		return ChildEWSStatus{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	status := ChildEWSStatus{
		StudentProfileID: studentProfileID,
		RiskLevel:        "LOW",
		Referrals:        make([]CounselingReferral, 0),
	}

	if err := r.pool.QueryRow(qCtx, `
		SELECT
			(SELECT COUNT(*) FROM attendances WHERE student_profile_id = $1::uuid AND status = 'ABSENT' AND date >= CURRENT_DATE - INTERVAL '30 days'),
			(SELECT COALESCE(SUM(points), 0) FROM discipline_points WHERE student_profile_id = $1::uuid AND point_type = 'VIOLATION')
	`, studentProfileID).Scan(&status.AbsentDays30d, &status.ViolationPoints); err != nil {
		return ChildEWSStatus{}, fmt.Errorf("gagal menghitung metrik EWS anak: %w", err)
	}

	switch {
	case status.AbsentDays30d >= 5 || status.ViolationPoints >= 50:
		status.RiskLevel = "HIGH"
	case status.AbsentDays30d >= 3 || status.ViolationPoints >= 25:
		status.RiskLevel = "MEDIUM"
	default:
		status.RiskLevel = "LOW"
	}

	// Hanya membaca counseling_referrals (jadwal/status rujukan) — DILARANG membaca counseling_logs!
	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, referred_by::text, reason, urgency, status, created_at
		FROM counseling_referrals
		WHERE student_profile_id = $1::uuid
		ORDER BY created_at DESC
	`, studentProfileID)
	if err != nil {
		return ChildEWSStatus{}, fmt.Errorf("gagal memuat rujukan anak: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var ref CounselingReferral
		if scanErr := rows.Scan(&ref.ID, &ref.StudentProfileID, &ref.ReferredBy, &ref.Reason, &ref.Urgency, &ref.Status, &ref.CreatedAt); scanErr != nil {
			return ChildEWSStatus{}, fmt.Errorf("gagal memindai rujukan anak: %w", scanErr)
		}
		status.Referrals = append(status.Referrals, ref)
	}
	return status, rows.Err()
}
