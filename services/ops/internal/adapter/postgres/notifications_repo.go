package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

// NotificationRecord merepresentasikan satu notifikasi in-app milik pengguna.
type NotificationRecord struct {
	ID         string     `json:"id"`
	UserID     string     `json:"userId"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Category   string     `json:"category"`
	EntityType *string    `json:"entityType,omitempty"`
	EntityID   *string    `json:"entityId,omitempty"`
	IsRead     bool       `json:"isRead"`
	ReadAt     *time.Time `json:"readAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

// ListNotifications mengambil notifikasi milik user aktif beserta total dan unreadCount.
func (r *Repository) ListNotifications(ctx context.Context, userID string, unreadOnly bool, p domain.Pagination) ([]NotificationRecord, int, int, error) {
	if r.pool == nil {
		return nil, 0, 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total, unreadCount int
	if err := r.pool.QueryRow(qCtx, `
		SELECT
			COUNT(*) FILTER (WHERE $2 = FALSE OR is_read = FALSE),
			COUNT(*) FILTER (WHERE is_read = FALSE)
		FROM notifications
		WHERE user_id = $1::uuid
	`, userID, unreadOnly).Scan(&total, &unreadCount); err != nil {
		return nil, 0, 0, fmt.Errorf("gagal menghitung notifikasi: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, user_id::text, title, body, category, entity_type, entity_id, is_read, read_at, created_at
		FROM notifications
		WHERE user_id = $1::uuid
		  AND ($2 = FALSE OR is_read = FALSE)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`, userID, unreadOnly, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, 0, fmt.Errorf("gagal memuat daftar notifikasi: %w", err)
	}
	defer rows.Close()

	items := make([]NotificationRecord, 0)
	for rows.Next() {
		var n NotificationRecord
		if scanErr := rows.Scan(
			&n.ID, &n.UserID, &n.Title, &n.Body, &n.Category,
			&n.EntityType, &n.EntityID, &n.IsRead, &n.ReadAt, &n.CreatedAt,
		); scanErr != nil {
			return nil, 0, 0, fmt.Errorf("gagal memindai notifikasi: %w", scanErr)
		}
		items = append(items, n)
	}
	return items, total, unreadCount, rows.Err()
}

// MarkNotificationRead menandai satu notifikasi sudah dibaca hanya jika milik userID.
func (r *Repository) MarkNotificationRead(ctx context.Context, id, userID string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE notifications
		SET is_read = TRUE, read_at = COALESCE(read_at, NOW())
		WHERE id = $1::uuid AND user_id = $2::uuid
	`, id, userID)
	if err != nil {
		return fmt.Errorf("gagal menandai notifikasi dibaca: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New("notifikasi tidak ditemukan")
	}
	return nil
}

// MarkAllNotificationsRead menandai seluruh notifikasi milik userID sebagai sudah dibaca.
func (r *Repository) MarkAllNotificationsRead(ctx context.Context, userID string) (int64, error) {
	if r.pool == nil {
		return 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE notifications
		SET is_read = TRUE, read_at = NOW()
		WHERE user_id = $1::uuid AND is_read = FALSE
	`, userID)
	if err != nil {
		return 0, fmt.Errorf("gagal menandai semua notifikasi dibaca: %w", err)
	}
	return tag.RowsAffected(), nil
}
