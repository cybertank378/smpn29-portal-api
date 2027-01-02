package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	workerhttp "github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/delivery/http"
	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/domain"
	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/jobs"
	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/logreader"
	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/usecase"
)

// Config menyimpan parameter inisialisasi microservice worker-service.
type Config struct {
	JWTSecret             string
	MoodleUpstreamLogPath string
	MoodleWorkerMap       string
	NotifyWebhookURL      string
	NotifyAPIKey          string
	MoodleAPIURL          string
	MoodleAPIToken        string
	R2Endpoint            string
	R2AccessKeyID         string
	R2SecretAccessKey     string
	R2Bucket              string
	R2Region              string
}

type redisQueueAdapter struct {
	rdb *goredis.Client
}

func (q redisQueueAdapter) Push(ctx context.Context, queue string, raw []byte) error {
	return q.rdb.RPush(ctx, queue, raw).Err()
}

func (q redisQueueAdapter) Pop(ctx context.Context, queue string) ([]byte, bool, error) {
	val, err := q.rdb.LPop(ctx, queue).Bytes()
	if err != nil {
		if errors.Is(err, goredis.Nil) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return val, true, nil
}

type pgAttendanceWriter struct {
	pool *pgxpool.Pool
}

func (w pgAttendanceWriter) WriteBatch(ctx context.Context, scans []domain.AttendanceScan) error {
	qCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	batch := &pgx.Batch{}
	for _, s := range scans {
		status := s.Status
		if status == "" {
			status = "PRESENT"
		}
		batch.Queue(`
			INSERT INTO attendances (student_profile_id, date, status, check_in_at, source)
			VALUES ($1::uuid, $2::date, $3, $4, 'WORKER_BURST')
			ON CONFLICT (student_profile_id, date) DO NOTHING
		`, s.StudentID, s.Timestamp.Format("2006-01-02"), status, s.Timestamp)
	}
	res := w.pool.SendBatch(qCtx, batch)
	defer func() {
		_ = res.Close()
	}()
	for range scans {
		if _, err := res.Exec(); err != nil {
			return err
		}
	}
	return nil
}

type pgParentLookup struct {
	pool *pgxpool.Pool
}

func (l pgParentLookup) FindParentUserIDs(ctx context.Context, studentProfileID string) ([]string, error) {
	if l.pool == nil {
		return nil, nil
	}
	qCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	rows, err := l.pool.Query(qCtx, `
		SELECT parent_user_id::text
		FROM parent_student_links
		WHERE student_profile_id = $1::uuid
	`, studentProfileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]string, 0)
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		ids = append(ids, uid)
	}
	return ids, rows.Err()
}

// Start mendaftarkan route HTTP monitor/scan/health/metrics dan menjalankan goroutine background worker.
func Start(
	ctx context.Context,
	app *fiber.App,
	cfg Config,
	pgPool *pgxpool.Pool,
	rdb *goredis.Client,
	revoker sharedmw.SessionRevoker,
	log *slog.Logger,
	pingFn func(ctx context.Context) (pgUp bool, redisUp bool),
) *sync.WaitGroup {
	workerMap := logreader.ParseWorkerMap(cfg.MoodleWorkerMap)
	handler := workerhttp.NewHandler(cfg.MoodleUpstreamLogPath, workerMap)
	qAdapter := redisQueueAdapter{rdb: rdb}
	handler.SetQueueStore(qAdapter)
	app.Use(handler.MetricsMiddleware())

	requireAuth := sharedmw.RequireAuth(cfg.JWTSecret, revoker, nil)
	healthFn := func(c *fiber.Ctx) error {
		checkCtx, cancel := context.WithTimeout(c.UserContext(), 3*time.Second)
		defer cancel()

		pgUp, redisUp := pingFn(checkCtx)
		pgStatus := "down"
		if pgUp {
			pgStatus = "up"
		}
		redisStatus := "down"
		if redisUp {
			redisStatus = "up"
		}
		if !pgUp || !redisUp {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"success": false,
				"error": fiber.Map{
					"code":    "DEPENDENCY_UNAVAILABLE",
					"message": "Sebagian layanan pendukung worker-service tidak tersedia.",
				},
			})
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"success": true,
			"data": fiber.Map{
				"status":  "ok",
				"service": "smpn29-portal-worker",
				"dependencies": fiber.Map{
					"postgres": pgStatus,
					"redis":    redisStatus,
				},
			},
		})
	}

	handler.RegisterRoutes(app, requireAuth, healthFn)
	workerhttp.RegisterDLQRoutes(app, requireAuth, rdb)

	attendanceWorker := usecase.NewAttendanceWorker(qAdapter, pgAttendanceWriter{pool: pgPool}, 100, 2*time.Second, log)
	attendanceWorker.SetParentLookup(pgParentLookup{pool: pgPool})
	dispatcherWorker := usecase.NewDispatcherWorker(qAdapter, 2, log)
	providers := jobs.NewProviders(jobs.ProviderConfig{
		NotifyWebhookURL:  cfg.NotifyWebhookURL,
		NotifyAPIKey:      cfg.NotifyAPIKey,
		MoodleAPIURL:      cfg.MoodleAPIURL,
		MoodleAPIToken:    cfg.MoodleAPIToken,
		R2Endpoint:        cfg.R2Endpoint,
		R2AccessKeyID:     cfg.R2AccessKeyID,
		R2SecretAccessKey: cfg.R2SecretAccessKey,
		R2Bucket:          cfg.R2Bucket,
		R2Region:          cfg.R2Region,
		PGPool:            pgPool,
	}, log)
	dispatcherWorker.SetHandlers(usecase.JobHandlers{
		Notify:           providers.HandleNotifyBroadcast,
		SyncCohort:       providers.HandleSyncMoodleCohort,
		GenerateRaporPDF: providers.HandleGenerateRaporPDF,
	})
	legacyRunner := jobs.NewRunner(pgPool, rdb, log)

	var wg sync.WaitGroup
	wg.Add(3)

	go func() {
		defer wg.Done()
		attendanceWorker.Run(ctx)
	}()

	go func() {
		defer wg.Done()
		dispatcherWorker.Run(ctx)
	}()

	go func() {
		defer wg.Done()
		legacyRunner.RunAttendanceConsumer(ctx)
	}()

	return &wg
}
