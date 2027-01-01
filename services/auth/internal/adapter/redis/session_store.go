package redis

import (
	"context"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const (
	oidcStatePrefix = "auth:oidc:state:"
	revokedPrefix   = "auth:revoked:"
	oidcStateTTL    = 5 * time.Minute
)

// SessionStore mengimplementasikan penyimpanan state CSRF dan revokasi sesi di Redis.
type SessionStore struct {
	rdb *goredis.Client
}

// NewSessionStore membuat instance SessionStore baru.
func NewSessionStore(rdb *goredis.Client) *SessionStore {
	return &SessionStore{rdb: rdb}
}

// SaveState menyimpan state CSRF OIDC sementara di Redis.
func (s *SessionStore) SaveState(ctx context.Context, state string) error {
	if s.rdb == nil {
		return errors.New("koneksi Redis belum diinisialisasi")
	}
	if state == "" {
		return errors.New("state CSRF tidak boleh kosong")
	}
	if err := s.rdb.Set(ctx, oidcStatePrefix+state, "1", oidcStateTTL).Err(); err != nil {
		return fmt.Errorf("gagal menyimpan state CSRF: %w", err)
	}
	return nil
}

// ConsumeState memvalidasi dan menghapus state CSRF secara atomik.
func (s *SessionStore) ConsumeState(ctx context.Context, state string) (bool, error) {
	if s.rdb == nil {
		return false, errors.New("koneksi Redis belum diinisialisasi")
	}
	if state == "" {
		return false, nil
	}
	_, err := s.rdb.GetDel(ctx, oidcStatePrefix+state).Result()
	if err != nil {
		if errors.Is(err, goredis.Nil) {
			return false, nil
		}
		return false, fmt.Errorf("gagal memvalidasi state CSRF: %w", err)
	}
	return true, nil
}

// RevokeSession menandai ID sesi (jti) sebagai dicabut di Redis selama sisa TTL token.
func (s *SessionStore) RevokeSession(ctx context.Context, jti string, ttl time.Duration) error {
	if s.rdb == nil {
		return errors.New("koneksi Redis belum diinisialisasi")
	}
	if jti == "" {
		return nil
	}
	if ttl <= 0 {
		ttl = time.Minute
	}
	if err := s.rdb.Set(ctx, revokedPrefix+jti, "1", ttl).Err(); err != nil {
		return fmt.Errorf("gagal mencabut sesi di Redis: %w", err)
	}
	return nil
}

// IsSessionRevoked memeriksa apakah ID sesi (jti) telah dicabut.
func (s *SessionStore) IsSessionRevoked(ctx context.Context, jti string) (bool, error) {
	if s.rdb == nil {
		return false, errors.New("koneksi Redis belum diinisialisasi")
	}
	if jti == "" {
		return false, nil
	}
	exists, err := s.rdb.Exists(ctx, revokedPrefix+jti).Result()
	if err != nil {
		return false, fmt.Errorf("gagal memeriksa revokasi sesi: %w", err)
	}
	return exists > 0, nil
}
