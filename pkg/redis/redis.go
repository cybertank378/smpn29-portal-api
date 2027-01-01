package redis

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Options menyimpan parameter koneksi Redis.
type Options struct {
	URL            string
	ConnectTimeout time.Duration
}

// Client membungkus redis.Client untuk cache, SWR Moodle, rate limiting, dan antrean worker.
type Client struct {
	rdb *redis.Client
}

// New membuat dan memverifikasi koneksi ke Redis.
func New(ctx context.Context, opts Options) (*Client, error) {
	if opts.URL == "" {
		return nil, errors.New("konfigurasi REDIS_URL wajib diisi")
	}

	redisOpts, err := redis.ParseURL(opts.URL)
	if err != nil {
		return nil, fmt.Errorf("gagal mengurai REDIS_URL: %w", err)
	}

	timeout := opts.ConnectTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	redisOpts.DialTimeout = timeout
	redisOpts.ReadTimeout = timeout
	redisOpts.WriteTimeout = timeout

	rdb := redis.NewClient(redisOpts)

	pingCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if err := rdb.Ping(pingCtx).Err(); err != nil {
		closeErr := rdb.Close()
		if closeErr != nil {
			return nil, fmt.Errorf("gagal ping ke Redis: %w (gagal menutup client: %v)", err, closeErr)
		}
		return nil, fmt.Errorf("gagal ping ke Redis: %w", err)
	}

	return &Client{rdb: rdb}, nil
}

// Raw mengembalikan instance *redis.Client yang aktif.
func (c *Client) Raw() *redis.Client {
	return c.rdb
}

// Ping memverifikasi konektivitas aktif ke Redis.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.rdb == nil {
		return errors.New("koneksi Redis belum diinisialisasi")
	}
	if err := c.rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping Redis gagal: %w", err)
	}
	return nil
}

// Close menutup koneksi ke Redis.
func (c *Client) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	if err := c.rdb.Close(); err != nil {
		return fmt.Errorf("gagal menutup koneksi Redis: %w", err)
	}
	return nil
}
