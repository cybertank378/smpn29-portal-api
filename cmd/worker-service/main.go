package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/config"
	postgres "github.com/smpn29jkt/smpn29-portal-api/pkg/database"
	redisadapter "github.com/smpn29jkt/smpn29-portal-api/pkg/redis"
	workersvc "github.com/smpn29jkt/smpn29-portal-api/services/worker"
)

const serviceName = "smpn29-portal-worker"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)

	cfg, err := config.Load()
	if err != nil {
		log.Error("gagal memuat konfigurasi worker-service", slog.Any("error", err))
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pgClient, err := postgres.New(ctx, postgres.Options{
		URL:             cfg.DatabaseURL,
		ConnectTimeout:  cfg.DBConnectTimeout,
		MaxConns:        cfg.DBMaxConns,
		MinConns:        cfg.DBMinConns,
		MaxConnLifetime: cfg.DBMaxConnLifetime,
		MaxConnIdleTime: cfg.DBMaxConnIdleTime,
	})
	if err != nil {
		log.Error("gagal menghubungkan PostgreSQL", slog.Any("error", err))
		os.Exit(1)
	}
	defer pgClient.Close()

	rdbClient, err := redisadapter.New(ctx, redisadapter.Options{
		URL:            cfg.RedisURL,
		ConnectTimeout: cfg.RedisConnectTimeout,
	})
	if err != nil {
		log.Error("gagal menghubungkan Redis", slog.Any("error", err))
		os.Exit(1)
	}
	defer func() {
		if closeErr := rdbClient.Close(); closeErr != nil {
			log.Error("gagal menutup koneksi Redis", slog.Any("error", closeErr))
		}
	}()

	app := fiber.New(fiber.Config{
		AppName:      serviceName,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	})

	app.Use(recover.New())
	app.Use(logger.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Join(cfg.AllowedOriginsList(), ","),
		AllowCredentials: true,
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization",
		AllowMethods:     "GET, POST, PUT, PATCH, DELETE, OPTIONS",
	}))

	wg := workersvc.Start(ctx, app, workersvc.Config{
		JWTSecret:             cfg.JWTSecret,
		MoodleUpstreamLogPath: cfg.MoodleUpstreamLogPath,
		MoodleWorkerMap:       cfg.MoodleWorkerMap,
		NotifyWebhookURL:      cfg.NotifyWebhookURL,
		NotifyAPIKey:          cfg.NotifyAPIKey,
		MoodleAPIURL:          cfg.MoodleAPIURL,
		MoodleAPIToken:        cfg.MoodleAPIToken,
		R2Endpoint:            cfg.R2Endpoint,
		R2AccessKeyID:         cfg.R2AccessKeyID,
		R2SecretAccessKey:     cfg.R2SecretAccessKey,
		R2Bucket:              cfg.R2Bucket,
		R2Region:              cfg.R2Region,
	}, pgClient.Pool(), rdbClient.Raw(), nil, log, func(checkCtx context.Context) (bool, bool) {
		return pgClient.Ping(checkCtx) == nil, rdbClient.Ping(checkCtx) == nil
	})

	listenAddr := ":" + cfg.AppPort
	serverErrCh := make(chan error, 1)
	go func() {
		log.Info("worker-service berjalan", slog.String("addr", listenAddr))
		serverErrCh <- app.Listen(listenAddr)
	}()

	select {
	case err := <-serverErrCh:
		if err != nil {
			log.Error("worker-service berhenti karena error", slog.Any("error", err))
			os.Exit(1)
		}
	case <-ctx.Done():
		log.Info("menerima sinyal shutdown, menutup worker-service")
		if err := app.ShutdownWithTimeout(cfg.ShutdownTimeout); err != nil {
			log.Error("gagal melakukan graceful shutdown HTTP worker-service", slog.Any("error", err))
		}
		wg.Wait()
	}
}
