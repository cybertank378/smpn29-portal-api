package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// ListTeacherDisciplinePoints memuat catatan poin kedisiplinan yang diinput oleh guru sendiri (recorded_by = p.ID).
func (r *Repository) ListTeacherDisciplinePoints(ctx context.Context, recordedBy, studentProfileID, pointType string) ([]domain.DisciplinePoint, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, point_type, category, points, description, occurred_on::text
		FROM discipline_points
		WHERE recorded_by = $1::uuid
		  AND ($2 = '' OR student_profile_id::text = $2)
		  AND ($3 = '' OR point_type = $3)
		ORDER BY occurred_on DESC, created_at DESC
	`, recordedBy, strings.TrimSpace(studentProfileID), strings.ToUpper(strings.TrimSpace(pointType)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat poin kedisiplinan guru: %w", err)
	}
	defer rows.Close()

	items := make([]domain.DisciplinePoint, 0)
	for rows.Next() {
		var dp domain.DisciplinePoint
		if scanErr := rows.Scan(&dp.ID, &dp.StudentProfileID, &dp.PointType, &dp.Category, &dp.Points, &dp.Description, &dp.OccurredOn); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai poin kedisiplinan guru: %w", scanErr)
		}
		items = append(items, dp)
	}
	return items, rows.Err()
}

// ListTeacherCounselingReferrals memuat daftar rujukan BK yang dikirim oleh guru sendiri (referred_by = p.ID).
// TIDAK pernah membaca atau mengekspos tabel counseling_logs (catatan konseling privat BK).
func (r *Repository) ListTeacherCounselingReferrals(ctx context.Context, referredBy string) ([]CounselingReferral, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, referred_by::text, reason, urgency, status
		FROM counseling_referrals
		WHERE referred_by = $1::uuid
		ORDER BY created_at DESC
	`, referredBy)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat rujukan BK guru: %w", err)
	}
	defer rows.Close()

	items := make([]CounselingReferral, 0)
	for rows.Next() {
		var ref CounselingReferral
		if scanErr := rows.Scan(&ref.ID, &ref.StudentProfileID, &ref.ReferredBy, &ref.Reason, &ref.Urgency, &ref.Status); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai rujukan BK guru: %w", scanErr)
		}
		items = append(items, ref)
	}
	return items, rows.Err()
}

// CreateTeacherCounselingReferral membuat rujukan BK baru oleh guru dengan status awal OPEN.
func (r *Repository) CreateTeacherCounselingReferral(ctx context.Context, referredBy, studentProfileID, reason, urgency string) (CounselingReferral, error) {
	if r.pool == nil {
		return CounselingReferral{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var ref CounselingReferral
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO counseling_referrals (student_profile_id, referred_by, reason, urgency, status)
		VALUES ($1::uuid, $2::uuid, $3, $4, 'OPEN')
		RETURNING id::text, student_profile_id::text, referred_by::text, reason, urgency, status
	`, studentProfileID, referredBy, reason, urgency).Scan(
		&ref.ID, &ref.StudentProfileID, &ref.ReferredBy, &ref.Reason, &ref.Urgency, &ref.Status,
	)
	if err != nil {
		return CounselingReferral{}, fmt.Errorf("gagal menyimpan rujukan BK guru: %w", err)
	}
	return ref, nil
}
