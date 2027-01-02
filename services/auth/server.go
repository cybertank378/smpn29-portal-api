package auth

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	authoidc "github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/adapter/oidc"
	authpg "github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/adapter/postgres"
	authrdb "github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/adapter/redis"
	authhttp "github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/delivery/http"
	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/usecase"
)

// Config menyimpan parameter inisialisasi microservice auth-service.
type Config struct {
	OIDCIssuerURL    string
	OIDCClientID     string
	OIDCClientSecret string
	OIDCRedirectURL  string
	JWTSecret        string
	JWTExpiry        time.Duration
	CookieDomain     string
	CookieSecure     bool
	DashboardURL     string
	MoodleSyncToken  string
}

// Register memasang seluruh route auth-service beserta healthcheck ke aplikasi Fiber.
func Register(
	app *fiber.App,
	cfg Config,
	pgPool *pgxpool.Pool,
	rdb *goredis.Client,
	log *slog.Logger,
	pingFn func(ctx context.Context) (pgUp bool, redisUp bool),
) {
	authRepo := authpg.NewAuthRepository(pgPool)
	sessionStore := authrdb.NewSessionStore(rdb)
	oidcClient := authoidc.New(authoidc.Config{
		IssuerURL:    cfg.OIDCIssuerURL,
		ClientID:     cfg.OIDCClientID,
		ClientSecret: cfg.OIDCClientSecret,
		RedirectURL:  cfg.OIDCRedirectURL,
	})
	authService := usecase.NewAuthService(authRepo, sessionStore, oidcClient, cfg.JWTSecret, cfg.JWTExpiry, log)
	handler := authhttp.NewHandler(authService, cfg.JWTSecret, authhttp.HandlerConfig{
		CookieDomain: cfg.CookieDomain,
		CookieSecure: cfg.CookieSecure,
		JWTExpiry:    cfg.JWTExpiry,
		DashboardURL: cfg.DashboardURL,
	})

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
					"message": "Sebagian layanan pendukung auth-service tidak tersedia.",
				},
			})
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"success": true,
			"data": fiber.Map{
				"status":  "ok",
				"service": "smpn29-auth-service",
				"dependencies": fiber.Map{
					"postgres": pgStatus,
					"redis":    redisStatus,
				},
			},
		})
	}

	handler.RegisterRoutes(app, sessionStore, healthFn)

	requireAuth := sharedmw.RequireAuth(cfg.JWTSecret, sessionStore, nil)
	adminHandler := authhttp.NewAdminHandler(authRepo, authRepo)
	adminHandler.RegisterRoutes(app, requireAuth)
	authhttp.RegisterRBACRoutes(app, requireAuth, authRepo, authRepo, rdb)

	moodleSyncHandler := authhttp.NewMoodleSyncHandler(authRepo, cfg.MoodleSyncToken)
	moodleSyncHandler.RegisterRoutes(app)
}
