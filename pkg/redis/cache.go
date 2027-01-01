package redis

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// GetBytes mengambil nilai byte mentah dari cache Redis.
func (c *Client) GetBytes(ctx context.Context, key string) ([]byte, bool, error) {
	if c == nil || c.rdb == nil {
		return nil, false, errors.New("koneksi Redis belum diinisialisasi")
	}
	data, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("gagal membaca cache Redis key=%s: %w", key, err)
	}
	return data, true, nil
}

// SetBytes menyimpan nilai byte ke Redis dengan TTL tertentu.
func (c *Client) SetBytes(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return errors.New("koneksi Redis belum diinisialisasi")
	}
	if err := c.rdb.Set(ctx, key, value, ttl).Err(); err != nil {
		return fmt.Errorf("gagal menyimpan cache Redis key=%s: %w", key, err)
	}
	return nil
}

// AcquireLock mencoba mengambil lock sederhana di Redis menggunakan SET NX EX.
func (c *Client) AcquireLock(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	if c == nil || c.rdb == nil {
		return false, errors.New("koneksi Redis belum diinisialisasi")
	}
	ok, err := c.rdb.SetNX(ctx, key, "1", ttl).Result()
	if err != nil {
		return false, fmt.Errorf("gagal mengambil lock Redis key=%s: %w", key, err)
	}
	return ok, nil
}

// ReleaseLock menghapus lock sederhana dari Redis.
func (c *Client) ReleaseLock(ctx context.Context, key string) error {
	if c == nil || c.rdb == nil {
		return errors.New("koneksi Redis belum diinisialisasi")
	}
	if err := c.rdb.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("gagal melepas lock Redis key=%s: %w", key, err)
	}
	return nil
}

// DeleteKey menghapus satu kunci cache dari Redis (digunakan untuk cache invalidation CMS).
func (c *Client) DeleteKey(ctx context.Context, key string) error {
	if c == nil || c.rdb == nil {
		return errors.New("koneksi Redis belum diinisialisasi")
	}
	if err := c.rdb.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("gagal menghapus cache Redis key=%s: %w", key, err)
	}
	return nil
}

// AllowRateLimit menerapkan rate limit jendela tetap (fixed-window) per kunci di Redis.
func (c *Client) AllowRateLimit(ctx context.Context, key string, limit int64, window time.Duration) (bool, error) {
	if c == nil || c.rdb == nil {
		return false, errors.New("koneksi Redis belum diinisialisasi")
	}
	count, err := c.rdb.Incr(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("gagal menambah counter rate limit key=%s: %w", key, err)
	}
	if count == 1 {
		if expErr := c.rdb.Expire(ctx, key, window).Err(); expErr != nil {
			return false, fmt.Errorf("gagal mengatur TTL rate limit key=%s: %w", key, expErr)
		}
	}
	return count <= limit, nil
}
