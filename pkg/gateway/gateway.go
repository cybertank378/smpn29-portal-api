package gateway

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/helmet"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/metrics"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
)

const (
	serviceName          = "smpn29-portal-api"
	healthTimeout        = 2 * time.Second
	defaultProxyTimeout  = 30 * time.Second
)

// RateLimiter membatasi jumlah permintaan per kunci secara terdistribusi (mis. Redis).
type RateLimiter interface {
	AllowRateLimit(ctx context.Context, key string, limit int64, window time.Duration) (bool, error)
}

// Config menyimpan URL downstream dan konfigurasi gateway.
type Config struct {
	AllowedOrigins     string
	ReadTimeout        time.Duration
	WriteTimeout       time.Duration
	IdleTimeout        time.Duration
	AuthServiceURL     string
	AcademicServiceURL string
	OpsServiceURL      string
	WorkerServiceURL   string
	RateLimiter        RateLimiter
}

type memoryLimiter struct {
	mu      sync.Mutex
	entries map[string]rateEntry
}

type rateEntry struct {
	count   int
	resetAt time.Time
}

func newMemoryLimiter() *memoryLimiter {
	return &memoryLimiter{entries: make(map[string]rateEntry)}
}

func (l *memoryLimiter) allow(key string, limit int, window time.Duration) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	// Eviksi berkala agar peta rate limiter tidak memakan memori berlebih
	if len(l.entries) > 10000 {
		for k, v := range l.entries {
			if now.After(v.resetAt) {
				delete(l.entries, k)
			}
		}
	}

	ent, ok := l.entries[key]
	if !ok || now.After(ent.resetAt) {
		l.entries[key] = rateEntry{count: 1, resetAt: now.Add(window)}
		return true
	}
	ent.count++
	l.entries[key] = ent
	return ent.count <= limit
}

// NewApp membangun instance Fiber API Gateway dengan seluruh middleware, reverse proxy streaming,
// health aggregation paralel, OpenAPI 3.0.3, dan Prometheus metrics.
func NewApp(cfg Config, log *slog.Logger) *fiber.App {
	if log == nil {
		log = slog.Default()
	}
	if cfg.AuthServiceURL == "" {
		cfg.AuthServiceURL = "http://smpn29-auth-svc:8081"
	}
	if cfg.AcademicServiceURL == "" {
		cfg.AcademicServiceURL = "http://smpn29-academic-svc:8082"
	}
	if cfg.OpsServiceURL == "" {
		cfg.OpsServiceURL = "http://smpn29-ops-svc:8083"
	}
	if cfg.WorkerServiceURL == "" {
		cfg.WorkerServiceURL = "http://smpn29-portal-worker:8084"
	}
	if cfg.AllowedOrigins == "" {
		cfg.AllowedOrigins = "https://www.smpn29jkt.sch.id,https://smpn29jkt.sch.id"
	}

	app := fiber.New(fiber.Config{
		AppName:      serviceName,
		BodyLimit:    12 * 1024 * 1024, // 12 MiB (10 MiB upload + overhead multipart)
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	})

	recorder := metrics.NewRecorder(serviceName)
	limiter := newMemoryLimiter()

	app.Use(recover.New())
	app.Use(requestid.New())
	app.Use(helmet.New())
	app.Use(logger.New())
	app.Use(recorder.Middleware())
	app.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.AllowedOrigins,
		AllowCredentials: true,
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization, X-Request-ID",
		AllowMethods:     "GET, POST, PUT, PATCH, DELETE, OPTIONS",
	}))

	// Rate limiting per IP untuk auth, feedback publik, dan seluruh mutasi.
	// Menggunakan RateLimiter terdistribusi (Redis) bila tersedia, dengan fallback aman ke memori.
	allowRequest := func(c *fiber.Ctx, key string, limit int, window time.Duration) bool {
		if cfg.RateLimiter != nil {
			allowed, err := cfg.RateLimiter.AllowRateLimit(c.UserContext(), "gw:rl:"+key, int64(limit), window)
			if err == nil {
				return allowed
			}
			log.Warn("rate limiter Redis gagal, beralih sementara ke in-memory", slog.String("key", key), slog.Any("error", err))
		}
		return limiter.allow(key, limit, window)
	}

	app.Use(func(c *fiber.Ctx) error {
		path := c.Path()
		method := c.Method()
		clientKey := c.IP()

		switch {
		case strings.HasPrefix(path, "/api/v1/auth/"):
			if !allowRequest(c, "auth:"+clientKey, 30, time.Minute) {
				return response.Error(c, fiber.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan autentikasi. Silakan coba kembali sebentar lagi.")
			}
		case path == "/api/v1/public/feedback" && method == fiber.MethodPost:
			if !allowRequest(c, "feedback:"+clientKey, 5, 10*time.Minute) {
				return response.Error(c, fiber.StatusTooManyRequests, "RATE_LIMITED", "Batas pengiriman pengaduan tercapai. Silakan coba kembali beberapa menit lagi.")
			}
		case method == fiber.MethodPost || method == fiber.MethodPut || method == fiber.MethodPatch || method == fiber.MethodDelete:
			if !allowRequest(c, "mut:"+clientKey, 60, time.Minute) {
				return response.Error(c, fiber.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan perubahan data. Silakan coba kembali sebentar lagi.")
			}
		}
		return c.Next()
	})

	// Endpoint observability, OpenAPI & Swagger UI
	app.Get("/", func(c *fiber.Ctx) error {
		return c.Redirect("/swagger", fiber.StatusFound)
	})
	app.Get("/health", parallelHealthHandler(cfg))
	app.Get("/metrics", recorder.Handler())
	app.Get("/openapi.json", openAPIHandler)
	app.Get("/swagger", swaggerUIHandler)
	app.Get("/docs", swaggerUIHandler)

	// Streaming reverse proxy handler (tidak men-buffer body file R2 ke RAM, tidak auto-follow 302)
	authProxy := makeStreamingProxy(cfg.AuthServiceURL, log)
	academicProxy := makeStreamingProxy(cfg.AcademicServiceURL, log)
	opsProxy := makeStreamingProxy(cfg.OpsServiceURL, log)
	workerProxy := makeStreamingProxy(cfg.WorkerServiceURL, log)

	// 1. Worker DLQ Admin (harus sebelum /api/v1/admin/*)
	app.Get("/api/v1/admin/dlq", workerProxy)
	app.Post("/api/v1/admin/dlq/retry", workerProxy)

	// 2. Auth & Admin RBAC
	app.All("/api/v1/auth/*", authProxy)
	app.All("/api/v1/admin/*", authProxy)

	// 2. Academic & Moodle Bridge
	// Rute sirkulasi perpustakaan anak & siswa dilayani oleh ops-service (harus sebelum wildcard)
	app.Get("/api/v1/parent/children/:studentId/library-loans", opsProxy)
	app.Get("/api/v1/student/library-loans", opsProxy)

	app.All("/api/v1/executive/*", academicProxy)
	app.All("/api/v1/curriculum/*", academicProxy)
	app.All("/api/v1/student-affairs/*", academicProxy)
	app.All("/api/v1/counseling/*", academicProxy)
	app.All("/api/v1/teacher/*", academicProxy)
	app.All("/api/v1/duty-teacher/*", academicProxy)
	app.All("/api/v1/homeroom/*", academicProxy)
	app.All("/api/v1/student/*", academicProxy)
	app.All("/api/v1/parent/*", academicProxy)
	app.All("/api/v1/moodle-bridge/*", academicProxy)
	app.All("/api/v1/reports/*", academicProxy)

	// 3. Master Data Lookup (Single Source of Truth, read-only + cache Redis)
	app.Get("/api/v1/master/academic-years/active", academicProxy)
	app.Get("/api/v1/master/classes", academicProxy)
	app.Get("/api/v1/master/subjects", academicProxy)
	app.Get("/api/v1/master/rooms", opsProxy)
	app.Get("/api/v1/master/teachers", opsProxy)
	app.Get("/api/v1/master/students", opsProxy)

	// 4. Ops, CMS Publik, & Local/R2 Streaming Files
	app.All("/api/v1/public/*", opsProxy)
	app.All("/api/v1/cms/*", opsProxy)
	app.All("/api/v1/administration/*", opsProxy)
	app.All("/api/v1/facilities/*", opsProxy)
	app.All("/api/v1/library/*", opsProxy)
	app.All("/api/v1/files/*", opsProxy)
	app.All("/api/v1/notifications/*", opsProxy)
	app.All("/api/v1/finance/*", opsProxy)

	// 4. Worker & Live Traffic Monitor
	app.Get("/api/v1/monitor", workerProxy)
	app.Post("/api/v1/attendance/scan", workerProxy)

	return app
}

func makeStreamingProxy(targetRaw string, log *slog.Logger) fiber.Handler {
	target, err := url.Parse(strings.TrimRight(targetRaw, "/"))
	if err != nil {
		log.Error("URL upstream gateway tidak valid", slog.String("target", targetRaw), slog.Any("error", err))
		return func(c *fiber.Ctx) error {
			return response.Error(c, fiber.StatusBadGateway, "UPSTREAM_UNAVAILABLE", "Konfigurasi layanan tujuan tidak valid.")
		}
	}

	rp := httputil.NewSingleHostReverseProxy(target)
	rp.FlushInterval = -1 // Flush langsung untuk streaming file R2 hemat RAM
	rp.Transport = &http.Transport{
		ResponseHeaderTimeout: defaultProxyTimeout,
		MaxIdleConnsPerHost:   64,
		IdleConnTimeout:       60 * time.Second,
	}

	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		req.Host = target.Host
		if req.Header.Get("X-Forwarded-Proto") == "" {
			if req.TLS != nil {
				req.Header.Set("X-Forwarded-Proto", "https")
			} else {
				req.Header.Set("X-Forwarded-Proto", "http")
			}
		}
	}

	rp.ErrorHandler = func(w http.ResponseWriter, req *http.Request, proxyErr error) {
		log.Error("upstream gateway tidak tersedia",
			slog.String("target", target.String()),
			slog.String("path", req.URL.Path),
			slog.Any("error", proxyErr),
		)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusBadGateway)
		if encErr := json.NewEncoder(w).Encode(response.ErrorEnvelope{
			Success: false,
			Error: response.ErrorDetail{
				Code:    "UPSTREAM_UNAVAILABLE",
				Message: "Layanan tujuan sedang tidak tersedia. Silakan coba beberapa saat lagi.",
			},
		}); encErr != nil {
			log.Error("gagal menulis respons error gateway", slog.Any("error", encErr))
		}
	}

	return adaptor.HTTPHandler(rp)
}

func parallelHealthHandler(cfg Config) fiber.Handler {
	client := &http.Client{Timeout: healthTimeout}
	targets := map[string]string{
		"auth":     strings.TrimRight(cfg.AuthServiceURL, "/") + "/health",
		"academic": strings.TrimRight(cfg.AcademicServiceURL, "/") + "/health",
		"ops":      strings.TrimRight(cfg.OpsServiceURL, "/") + "/health",
		"worker":   strings.TrimRight(cfg.WorkerServiceURL, "/") + "/health",
	}

	return func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), healthTimeout)
		defer cancel()

		statuses := make(map[string]string, len(targets))
		var mu sync.Mutex
		var wg sync.WaitGroup
		allUp := true

		for name, healthURL := range targets {
			wg.Add(1)
			go func(svc, urlStr string) {
				defer wg.Done()
				status := "down"
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
				if err == nil {
					resp, doErr := client.Do(req)
					if doErr == nil {
						_ = resp.Body.Close()
						if resp.StatusCode == http.StatusOK {
							status = "up"
						}
					}
				}
				mu.Lock()
				statuses[svc] = status
				if status != "up" {
					allUp = false
				}
				mu.Unlock()
			}(name, healthURL)
		}
		wg.Wait()

		httpStatus := fiber.StatusOK
		overall := "ok"
		if !allUp {
			httpStatus = fiber.StatusServiceUnavailable
			overall = "degraded"
		}
		return response.Success(c, httpStatus, fiber.Map{
			"status":     overall,
			"service":    serviceName,
			"downstream": statuses,
		}, nil)
	}
}
