package audit

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const recordTimeout = 3 * time.Second

// Entry menyimpan payload pencatatan mutasi Master Data ke tabel audit_logs.
type Entry struct {
	ActorID    string
	Action     string
	EntityType string
	EntityID   string
	IPAddress  string
	UserAgent  string
	OldData    any
	NewData    any
}

// Record menyisipkan satu baris ke tabel audit_logs.
func Record(ctx context.Context, pool *pgxpool.Pool, entry Entry) error {
	if pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	meta := map[string]any{}
	if entry.OldData != nil {
		meta["oldData"] = entry.OldData
	}
	if entry.NewData != nil {
		meta["newData"] = entry.NewData
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		metaBytes = []byte("{}")
	}

	qCtx, cancel := context.WithTimeout(ctx, recordTimeout)
	defer cancel()

	_, err = pool.Exec(qCtx, `
		INSERT INTO audit_logs (actor_id, action, entity_type, entity_id, ip_address, user_agent, metadata)
		VALUES (NULLIF($1, '')::uuid, $2, $3, NULLIF($4, ''), NULLIF($5, '')::inet, NULLIF($6, ''), $7::jsonb)
	`, entry.ActorID, entry.Action, entry.EntityType, entry.EntityID, entry.IPAddress, entry.UserAgent, string(metaBytes))
	return err
}

// RecordAsync menjalankan pencatatan audit best-effort dengan log warning bila gagal.
func RecordAsync(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger, entry Entry) {
	if pool == nil {
		return
	}
	if err := Record(ctx, pool, entry); err != nil && log != nil {
		log.Warn("gagal mencatat audit log", slog.String("action", entry.Action), slog.String("entityType", entry.EntityType), slog.Any("error", err))
	}
}
