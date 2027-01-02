package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var ErrDisciplineActionNotFound = errors.New("tindak lanjut kedisiplinan tidak ditemukan")

// DisciplineWatchlistItem merepresentasikan siswa yang melewati ambang batas poin pelanggaran.
type DisciplineWatchlistItem struct {
	StudentProfileID     string  `json:"studentProfileId"`
	StudentName          string  `json:"studentName"`
	NIS                  string  `json:"nis"`
	ClassName            *string `json:"className,omitempty"`
	ViolationCount       int64   `json:"violationCount"`
	TotalViolationPoints int64   `json:"totalViolationPoints"`
	LastActionType       *string `json:"lastActionType,omitempty"`
	LastActionStatus     *string `json:"lastActionStatus,omitempty"`
}

// DisciplineAction merepresentasikan SP1-SP3, panggilan orang tua, atau skorsing.
type DisciplineAction struct {
	ID                 string  `json:"id"`
	StudentProfileID   string  `json:"studentProfileId"`
	StudentName        *string `json:"studentName,omitempty"`
	ActionType         string  `json:"actionType"`
	TotalPointsAtIssue int     `json:"totalPointsAtIssue"`
	Reason             string  `json:"reason"`
	ScheduledDate      *string `json:"scheduledDate,omitempty"`
	Status             string  `json:"status"`
	ResolutionNotes    *string `json:"resolutionNotes,omitempty"`
	IssuedBy           *string `json:"issuedBy,omitempty"`
}

// GetDisciplineWatchlist memuat siswa dengan akumulasi poin pelanggaran >= minPoints beserta SP terakhir.
func (r *Repository) GetDisciplineWatchlist(ctx context.Context, minPoints int) ([]DisciplineWatchlistItem, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT sp.id::text, u.full_name, sp.nis, c.name,
		       COUNT(dp.id) AS violation_count,
		       COALESCE(SUM(dp.points), 0) AS total_points,
		       la.action_type, la.status
		FROM student_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		LEFT JOIN classes c ON c.id = sp.current_class_id
		INNER JOIN discipline_points dp ON dp.student_profile_id = sp.id AND dp.point_type = 'VIOLATION'
		LEFT JOIN LATERAL (
			SELECT action_type, status
			FROM student_discipline_actions sda
			WHERE sda.student_profile_id = sp.id
			ORDER BY sda.created_at DESC
			LIMIT 1
		) la ON TRUE
		GROUP BY sp.id, u.full_name, sp.nis, c.name, la.action_type, la.status
		HAVING COALESCE(SUM(dp.points), 0) >= $1
		ORDER BY total_points DESC, u.full_name ASC
	`, minPoints)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat watchlist kedisiplinan: %w", err)
	}
	defer rows.Close()

	items := make([]DisciplineWatchlistItem, 0)
	for rows.Next() {
		var it DisciplineWatchlistItem
		if scanErr := rows.Scan(
			&it.StudentProfileID, &it.StudentName, &it.NIS, &it.ClassName,
			&it.ViolationCount, &it.TotalViolationPoints, &it.LastActionType, &it.LastActionStatus,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai watchlist kedisiplinan: %w", scanErr)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ListDisciplineActions memuat daftar SP & panggilan orang tua dengan filter opsional.
func (r *Repository) ListDisciplineActions(ctx context.Context, studentProfileID, actionType, status string) ([]DisciplineAction, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT sda.id::text, sda.student_profile_id::text, u.full_name,
		       sda.action_type, sda.total_points_at_issue, sda.reason,
		       sda.scheduled_date::text, sda.status, sda.resolution_notes, sda.issued_by::text
		FROM student_discipline_actions sda
		INNER JOIN student_profiles sp ON sp.id = sda.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		WHERE ($1 = '' OR sda.student_profile_id::text = $1)
		  AND ($2 = '' OR sda.action_type = $2)
		  AND ($3 = '' OR sda.status = $3)
		ORDER BY sda.created_at DESC
	`, strings.TrimSpace(studentProfileID), strings.ToUpper(strings.TrimSpace(actionType)), strings.ToUpper(strings.TrimSpace(status)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar tindak lanjut kedisiplinan: %w", err)
	}
	defer rows.Close()

	items := make([]DisciplineAction, 0)
	for rows.Next() {
		var a DisciplineAction
		if scanErr := rows.Scan(
			&a.ID, &a.StudentProfileID, &a.StudentName,
			&a.ActionType, &a.TotalPointsAtIssue, &a.Reason,
			&a.ScheduledDate, &a.Status, &a.ResolutionNotes, &a.IssuedBy,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai tindak lanjut kedisiplinan: %w", scanErr)
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

// CreateDisciplineAction menerbitkan SP/panggilan orang tua sambil otomatis menghitung total poin pelanggaran siswa saat ini.
func (r *Repository) CreateDisciplineAction(ctx context.Context, issuedBy string, in DisciplineAction) (DisciplineAction, error) {
	if r.pool == nil {
		return DisciplineAction{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var totalPoints int
	if err := r.pool.QueryRow(qCtx, `
		SELECT COALESCE(SUM(points), 0)
		FROM discipline_points
		WHERE student_profile_id = $1::uuid AND point_type = 'VIOLATION'
	`, in.StudentProfileID).Scan(&totalPoints); err != nil {
		return DisciplineAction{}, fmt.Errorf("gagal menghitung total poin pelanggaran siswa: %w", err)
	}

	in.TotalPointsAtIssue = totalPoints
	in.Status = "ISSUED"
	in.IssuedBy = &issuedBy
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO student_discipline_actions (student_profile_id, action_type, total_points_at_issue, reason, scheduled_date, status, issued_by)
		VALUES ($1::uuid, $2, $3, $4, NULLIF($5, '')::date, 'ISSUED', $6::uuid)
		RETURNING id::text
	`, in.StudentProfileID, in.ActionType, totalPoints, in.Reason, derefStr(in.ScheduledDate), issuedBy).Scan(&in.ID)
	if err != nil {
		return DisciplineAction{}, fmt.Errorf("gagal menyimpan tindak lanjut kedisiplinan: %w", err)
	}
	return in, nil
}

// UpdateDisciplineAction memperbarui status (DELIVERED/RESOLVED) dan catatan hasil pertemuan orang tua.
func (r *Repository) UpdateDisciplineAction(ctx context.Context, id, status string, resolutionNotes *string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE student_discipline_actions
		SET status = $1,
		    resolution_notes = COALESCE($2, resolution_notes)
		WHERE id = $3::uuid
	`, status, resolutionNotes, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui tindak lanjut kedisiplinan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDisciplineActionNotFound
	}
	return nil
}
