package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/config"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/gateway"
	redisadapter "github.com/smpn29jkt/smpn29-portal-api/pkg/redis"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)

	cfg, err := config.Load()
	if err != nil {
		log.Error("gagal memuat konfigurasi gateway", slog.Any("error", err))
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var rateLimiter gateway.RateLimiter
	if cfg.RedisURL != "" {
		rdbClient, rdbErr := redisadapter.New(ctx, redisadapter.Options{
			URL:            cfg.RedisURL,
			ConnectTimeout: cfg.RedisConnectTimeout,
		})
		if rdbErr != nil {
			log.Warn("gagal menghubungkan Redis untuk rate limiter gateway, menggunakan in-memory fallback", slog.Any("error", rdbErr))
		} else {
			rateLimiter = rdbClient
			defer func() {
				if closeErr := rdbClient.Close(); closeErr != nil {
					log.Error("gagal menutup koneksi Redis gateway", slog.Any("error", closeErr))
				}
			}()
		}
	}

	app := gateway.NewApp(gateway.Config{
		AllowedOrigins:     strings.Join(cfg.AllowedOriginsList(), ","),
		ReadTimeout:        cfg.ReadTimeout,
		WriteTimeout:       cfg.WriteTimeout,
		IdleTimeout:        cfg.IdleTimeout,
		AuthServiceURL:     cfg.AuthServiceURL,
		AcademicServiceURL: cfg.AcademicServiceURL,
		OpsServiceURL:      cfg.OpsServiceURL,
		WorkerServiceURL:   cfg.WorkerServiceURL,
		RateLimiter:        rateLimiter,
	}, log)

	listenAddr := ":" + cfg.AppPort
	serverErrCh := make(chan error, 1)
	go func() {
		log.Info("API Gateway smpn29-portal-api berjalan", slog.String("addr", listenAddr))
		serverErrCh <- app.Listen(listenAddr)
	}()

	select {
	case err := <-serverErrCh:
		if err != nil {
			log.Error("API Gateway berhenti karena error", slog.Any("error", err))
			os.Exit(1)
		}
	case <-ctx.Done():
		log.Info("menerima sinyal shutdown, menutup API Gateway")
		if err := app.ShutdownWithTimeout(cfg.ShutdownTimeout); err != nil {
			log.Error("gagal melakukan graceful shutdown gateway", slog.Any("error", err))
			os.Exit(1)
		}
	}
}
