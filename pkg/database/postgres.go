package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Options menyimpan parameter koneksi pool PostgreSQL melalui PgBouncer.
type Options struct {
	URL             string
	ConnectTimeout  time.Duration
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

// Client membungkus pgxpool.Pool agar mudah di-inject ke adapter repository dan health check.
type Client struct {
	pool *pgxpool.Pool
}

// New membuat koneksi pool PostgreSQL yang kompatibel dengan PgBouncer mode transaction.
func New(ctx context.Context, opts Options) (*Client, error) {
	if opts.URL == "" {
		return nil, errors.New("konfigurasi DATABASE_URL wajib diisi")
	}

	poolCfg, err := pgxpool.ParseConfig(opts.URL)
	if err != nil {
		return nil, fmt.Errorf("gagal mengurai DATABASE_URL: %w", err)
	}

	// PgBouncer mode transaction tidak menyimpan prepared statement lintas transaksi.
	// QueryExecModeExec tetap mengirim parameterized query tanpa membuat named prepared statement.
	poolCfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec

	if opts.MaxConns > 0 {
		poolCfg.MaxConns = opts.MaxConns
	}
	if opts.MinConns >= 0 {
		poolCfg.MinConns = opts.MinConns
	}
	if opts.MaxConnLifetime > 0 {
		poolCfg.MaxConnLifetime = opts.MaxConnLifetime
	}
	if opts.MaxConnIdleTime > 0 {
		poolCfg.MaxConnIdleTime = opts.MaxConnIdleTime
	}

	timeout := opts.ConnectTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	poolCfg.ConnConfig.ConnectTimeout = timeout
	poolCfg.HealthCheckPeriod = 30 * time.Second

	connCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(connCtx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat pool PostgreSQL: %w", err)
	}

	if err := pool.Ping(connCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("gagal melakukan ping ke PostgreSQL: %w", err)
	}

	return &Client{pool: pool}, nil
}

// Pool mengembalikan instance pgxpool.Pool yang aktif.
func (c *Client) Pool() *pgxpool.Pool {
	return c.pool
}

// Ping memverifikasi konektivitas aktif ke PostgreSQL.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	if err := c.pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping PostgreSQL gagal: %w", err)
	}
	return nil
}

// Close menutup seluruh koneksi di dalam pool.
func (c *Client) Close() {
	if c != nil && c.pool != nil {
		c.pool.Close()
	}
}
