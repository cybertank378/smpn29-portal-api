package moodle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

const (
	defaultTimeout   = 5 * time.Second
	defaultFreshTTL  = 5 * time.Minute
	defaultStaleTTL  = 15 * time.Minute
	refreshLockTTL   = 30 * time.Second
	maxResponseBytes = 2 << 20
)

// CacheStore mendefinisikan operasi Redis untuk cache stale-while-revalidate Moodle.
type CacheStore interface {
	GetBytes(ctx context.Context, key string) ([]byte, bool, error)
	SetBytes(ctx context.Context, key string, value []byte, ttl time.Duration) error
	AcquireLock(ctx context.Context, key string, ttl time.Duration) (bool, error)
	ReleaseLock(ctx context.Context, key string) error
}

// Config menyimpan konfigurasi koneksi Moodle REST API.
type Config struct {
	APIURL   string
	APIToken string
	Timeout  time.Duration
	FreshTTL time.Duration
	StaleTTL time.Duration
}

// Result menyimpan respons JSON mentah Moodle beserta status cache SWR.
type Result struct {
	Payload     json.RawMessage
	CacheStatus string // "hit", "stale", "miss"
}

// Client membungkus panggilan Moodle Web Service dengan cache Redis SWR wajib (5–15 menit).
type Client struct {
	apiURL     string
	apiToken   string
	freshTTL   time.Duration
	staleTTL   time.Duration
	httpClient *http.Client
	cache      CacheStore
	log        *slog.Logger
}

type cachedEnvelope struct {
	Payload   json.RawMessage `json:"payload"`
	FetchedAt int64           `json:"fetchedAt"`
}

// New membuat instance Moodle Bridge client.
func New(cfg Config, cache CacheStore, log *slog.Logger) *Client {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	freshTTL := cfg.FreshTTL
	if freshTTL <= 0 {
		freshTTL = defaultFreshTTL
	}
	staleTTL := cfg.StaleTTL
	if staleTTL <= freshTTL {
		staleTTL = defaultStaleTTL
	}
	if log == nil {
		log = slog.Default()
	}
	return &Client{
		apiURL:     cfg.APIURL,
		apiToken:   cfg.APIToken,
		freshTTL:   freshTTL,
		staleTTL:   staleTTL,
		httpClient: &http.Client{Timeout: timeout},
		cache:      cache,
		log:        log,
	}
}

// GetCourses mengambil daftar kursus Moodle dengan cache SWR Redis.
func (c *Client) GetCourses(ctx context.Context) (Result, error) {
	return c.callWithSWR(ctx, "academic:moodle:courses", "core_course_get_courses")
}

// GetAssignments mengambil daftar tugas Moodle dengan cache SWR Redis.
func (c *Client) GetAssignments(ctx context.Context) (Result, error) {
	return c.callWithSWR(ctx, "academic:moodle:assignments", "mod_assign_get_assignments")
}

// GetGrades mengambil ringkasan nilai LMS/CBT Moodle dengan cache SWR Redis.
func (c *Client) GetGrades(ctx context.Context) (Result, error) {
	return c.callWithSWR(ctx, "academic:moodle:grades", "gradereport_user_get_grade_items")
}

// GetDashboardSummary menyediakan ringkasan kursus & tugas untuk dashboard Siswa/Guru/Ortu.
func (c *Client) GetDashboardSummary(ctx context.Context) (map[string]any, error) {
	courses, err := c.GetCourses(ctx)
	if err != nil {
		return nil, err
	}
	assignments, err := c.GetAssignments(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"courses":          courses.Payload,
		"coursesCache":     courses.CacheStatus,
		"assignments":      assignments.Payload,
		"assignmentsCache": assignments.CacheStatus,
	}, nil
}

func (c *Client) callWithSWR(ctx context.Context, cacheKey, wsFunction string) (Result, error) {
	if c.apiURL == "" || c.apiToken == "" {
		return Result{}, errors.New("konfigurasi MOODLE_API_URL atau MOODLE_API_TOKEN belum diisi")
	}

	if c.cache != nil {
		raw, found, err := c.cache.GetBytes(ctx, cacheKey)
		if err != nil {
			c.log.Warn("gagal membaca cache Moodle Redis", slog.String("key", cacheKey), slog.Any("error", err))
		} else if found {
			var env cachedEnvelope
			if jsonErr := json.Unmarshal(raw, &env); jsonErr == nil && len(env.Payload) > 0 {
				if time.Since(time.Unix(env.FetchedAt, 0)) < c.freshTTL {
					return Result{Payload: env.Payload, CacheStatus: "hit"}, nil
				}
				c.triggerRefresh(cacheKey, wsFunction)
				return Result{Payload: env.Payload, CacheStatus: "stale"}, nil
			}
		}
	}

	payload, err := c.fetchAndCache(ctx, cacheKey, wsFunction)
	if err != nil {
		return Result{}, err
	}
	return Result{Payload: payload, CacheStatus: "miss"}, nil
}

func (c *Client) triggerRefresh(cacheKey, wsFunction string) {
	if c.cache == nil {
		return
	}
	lockKey := cacheKey + ":lock"
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), c.httpClient.Timeout+2*time.Second)
		defer cancel()

		locked, err := c.cache.AcquireLock(bgCtx, lockKey, refreshLockTTL)
		if err != nil || !locked {
			return
		}
		defer func() {
			if relErr := c.cache.ReleaseLock(bgCtx, lockKey); relErr != nil {
				c.log.Warn("gagal melepas lock refresh Moodle", slog.String("key", lockKey), slog.Any("error", relErr))
			}
		}()

		if _, err := c.fetchAndCache(bgCtx, cacheKey, wsFunction); err != nil {
			c.log.Warn("refresh SWR Moodle gagal", slog.String("key", cacheKey), slog.Any("error", err))
		}
	}()
}

func (c *Client) fetchAndCache(ctx context.Context, cacheKey, wsFunction string) (json.RawMessage, error) {
	endpoint, err := url.Parse(c.apiURL)
	if err != nil {
		return nil, fmt.Errorf("MOODLE_API_URL tidak valid: %w", err)
	}
	q := endpoint.Query()
	q.Set("wstoken", c.apiToken)
	q.Set("wsfunction", wsFunction)
	q.Set("moodlewsrestformat", "json")
	endpoint.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat permintaan Moodle: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gagal menghubungi Moodle API: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca respons Moodle API: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Moodle API mengembalikan status HTTP %d", resp.StatusCode)
	}
	if !json.Valid(body) {
		return nil, errors.New("respons Moodle API bukan JSON valid")
	}

	if c.cache != nil {
		envBytes, marshalErr := json.Marshal(cachedEnvelope{
			Payload:   json.RawMessage(body),
			FetchedAt: time.Now().Unix(),
		})
		if marshalErr == nil {
			if setErr := c.cache.SetBytes(ctx, cacheKey, envBytes, c.staleTTL); setErr != nil {
				c.log.Warn("gagal menyimpan cache Moodle ke Redis", slog.String("key", cacheKey), slog.Any("error", setErr))
			}
		}
	}
	return json.RawMessage(body), nil
}
