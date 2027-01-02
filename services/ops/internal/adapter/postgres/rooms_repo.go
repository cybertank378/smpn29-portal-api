package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// RoomRecord merepresentasikan satu baris Master Data tabel rooms.
type RoomRecord struct {
	ID       string  `json:"id"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	RoomType string  `json:"roomType"`
	Building *string `json:"building,omitempty"`
	Capacity *int    `json:"capacity,omitempty"`
	IsActive bool    `json:"isActive"`
}

// ErrMasterInUse dikembalikan saat data master masih dirujuk tabel transaksi (FK 23503).
var ErrMasterInUse = errors.New("data master masih digunakan oleh data transaksi")

// ErrDuplicateCode dikembalikan saat kode master sudah terdaftar (unique 23505).
var ErrDuplicateCode = errors.New("kode data master sudah digunakan")

// IsFKViolation memeriksa apakah error PostgreSQL adalah pelanggaran foreign key (23503).
func IsFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// IsUniqueViolation memeriksa apakah error PostgreSQL adalah pelanggaran unique constraint (23505).
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// ListRooms mengambil daftar Master Data ruangan & laboratorium.
func (r *Repository) ListRooms(ctx context.Context, roomType string, activeOnly bool) ([]RoomRecord, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, code, name, room_type, building, capacity, is_active
		FROM rooms
		WHERE ($1 = '' OR room_type = $1)
		  AND ($2 = FALSE OR is_active = TRUE)
		ORDER BY room_type ASC, code ASC
	`, strings.ToUpper(strings.TrimSpace(roomType)), activeOnly)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat master ruang: %w", err)
	}
	defer rows.Close()

	items := make([]RoomRecord, 0)
	for rows.Next() {
		var rec RoomRecord
		if err := rows.Scan(&rec.ID, &rec.Code, &rec.Name, &rec.RoomType, &rec.Building, &rec.Capacity, &rec.IsActive); err != nil {
			return nil, fmt.Errorf("gagal memindai master ruang: %w", err)
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

// CreateRoom menambahkan ruangan/lab baru ke tabel master rooms.
func (r *Repository) CreateRoom(ctx context.Context, actorID string, input RoomRecord) (RoomRecord, error) {
	if r.pool == nil {
		return RoomRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var created RoomRecord
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO rooms (code, name, room_type, building, capacity, is_active, created_by, updated_by)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, NULLIF($7, '')::uuid, NULLIF($7, '')::uuid)
		RETURNING id::text, code, name, room_type, building, capacity, is_active
	`, strings.ToUpper(strings.TrimSpace(input.Code)), strings.TrimSpace(input.Name),
		strings.ToUpper(strings.TrimSpace(input.RoomType)), derefString(input.Building), input.Capacity, input.IsActive, actorID).
		Scan(&created.ID, &created.Code, &created.Name, &created.RoomType, &created.Building, &created.Capacity, &created.IsActive)
	if err != nil {
		if IsUniqueViolation(err) {
			return RoomRecord{}, ErrDuplicateCode
		}
		return RoomRecord{}, fmt.Errorf("gagal membuat master ruang: %w", err)
	}
	return created, nil
}

// UpdateRoom memperbarui ruangan/lab di tabel master rooms.
func (r *Repository) UpdateRoom(ctx context.Context, id, actorID string, input RoomRecord) (RoomRecord, error) {
	if r.pool == nil {
		return RoomRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var updated RoomRecord
	err := r.pool.QueryRow(qCtx, `
		UPDATE rooms
		SET code = $2, name = $3, room_type = $4, building = NULLIF($5, ''), capacity = $6, is_active = $7,
		    updated_by = NULLIF($8, '')::uuid
		WHERE id = $1::uuid
		RETURNING id::text, code, name, room_type, building, capacity, is_active
	`, id, strings.ToUpper(strings.TrimSpace(input.Code)), strings.TrimSpace(input.Name),
		strings.ToUpper(strings.TrimSpace(input.RoomType)), derefString(input.Building), input.Capacity, input.IsActive, actorID).
		Scan(&updated.ID, &updated.Code, &updated.Name, &updated.RoomType, &updated.Building, &updated.Capacity, &updated.IsActive)
	if err != nil {
		if IsUniqueViolation(err) {
			return RoomRecord{}, ErrDuplicateCode
		}
		return RoomRecord{}, fmt.Errorf("gagal memperbarui master ruang: %w", err)
	}
	return updated, nil
}

// DeleteRoom menghapus ruangan jika tidak sedang dirujuk oleh jadwal/booking/aset/tiket.
func (r *Repository) DeleteRoom(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM rooms WHERE id = $1::uuid`, id)
	if err != nil {
		if IsFKViolation(err) {
			return ErrMasterInUse
		}
		return fmt.Errorf("gagal menghapus master ruang: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New("ruangan tidak ditemukan")
	}
	return nil
}

// RoomExists memeriksa apakah room_id valid dan terdaftar di tabel master rooms.
func (r *Repository) RoomExists(ctx context.Context, roomID string) (bool, error) {
	if r.pool == nil {
		return false, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var exists bool
	if err := r.pool.QueryRow(qCtx, `SELECT EXISTS(SELECT 1 FROM rooms WHERE id = $1::uuid AND is_active = TRUE)`, roomID).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
