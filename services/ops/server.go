package ops

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	opsr2 "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/r2"
	opshttp "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/delivery/http"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

// Config menyimpan parameter inisialisasi microservice ops-service.
type Config struct {
	JWTSecret         string
	R2Endpoint        string
	R2AccessKeyID     string
	R2SecretAccessKey string
	R2Bucket          string
	R2Region          string
}

// Register memasang seluruh route ops-service ke aplikasi Fiber.
func Register(
	app *fiber.App,
	cfg Config,
	pgPool *pgxpool.Pool,
	cache domain.CacheStore,
	revoker sharedmw.SessionRevoker,
	log *slog.Logger,
	pingFn func(ctx context.Context) (pgUp bool, redisUp bool),
) error {
	var storage domain.ObjectStorage
	if cfg.R2Endpoint != "" && cfg.R2AccessKeyID != "" && cfg.R2SecretAccessKey != "" && cfg.R2Bucket != "" {
		r2Client, err := opsr2.New(opsr2.Config{
			Endpoint:        cfg.R2Endpoint,
			AccessKeyID:     cfg.R2AccessKeyID,
			SecretAccessKey: cfg.R2SecretAccessKey,
			Bucket:          cfg.R2Bucket,
			Region:          cfg.R2Region,
		})
		if err != nil {
			return err
		}
		storage = r2Client
	} else if log != nil {
		log.Warn("konfigurasi Cloudflare R2 belum lengkap; endpoint /api/v1/files/:id akan mengembalikan 503")
	}

	repo := opspg.NewRepository(pgPool)
	handler := opshttp.NewHandler(repo, cache, storage)
	handler.SetExtendedRepo(repo)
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
					"message": "Sebagian layanan pendukung ops-service tidak tersedia.",
				},
			})
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"success": true,
			"data": fiber.Map{
				"status":  "ok",
				"service": "smpn29-ops-service",
				"dependencies": fiber.Map{
					"postgres": pgStatus,
					"redis":    redisStatus,
				},
			},
		})
	}

	handler.RegisterRoutes(app, requireAuth, healthFn)
	opshttp.RegisterBulkRoutes(app, requireAuth, repo)
	opshttp.RegisterRolesCompleteRoutes(app, requireAuth, repo, cache)
	return nil
}
