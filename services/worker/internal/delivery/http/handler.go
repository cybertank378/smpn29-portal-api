package http

import (
	"encoding/json"
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/domain"
	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/logreader"
)

// Handler menyediakan endpoint monitor, scan presensi burst, healthcheck, dan Prometheus metrics.
type Handler struct {
	logPath       string
	workerMap     map[string]string
	queue         domain.QueueStore
	mu            sync.RWMutex
	startTimeUnix int64
	requestsTotal map[string]uint64
}

// SetQueueStore menyuntikkan penyimpanan antrean Redis untuk producer POST /api/v1/attendance/scan.
func (h *Handler) SetQueueStore(q domain.QueueStore) {
	h.queue = q
}

// NewHandler membuat instance Handler baru.
func NewHandler(logPath string, workerMap map[string]string) *Handler {
	return &Handler{
		logPath:       logPath,
		workerMap:     workerMap,
		startTimeUnix: time.Now().Unix(),
		requestsTotal: make(map[string]uint64),
	}
}

// MetricsMiddleware mencatat counter request HTTP worker-service.
func (h *Handler) MetricsMiddleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		err := c.Next()
		path := c.Route().Path
		if path == "" {
			path = c.Path()
		}
		key := c.Method() + "|" + path + "|" + strconv.Itoa(c.Response().StatusCode())
		h.mu.Lock()
		h.requestsTotal[key]++
		h.mu.Unlock()
		return err
	}
}

// RegisterRoutes mendaftarkan /health, /metrics, /api/v1/monitor, dan /api/v1/attendance/scan.
func (h *Handler) RegisterRoutes(app *fiber.App, requireAuth fiber.Handler, healthFn fiber.Handler) {
	app.Get("/health", healthFn)
	app.Get("/metrics", h.Metrics)
	app.Get("/api/v1/monitor", requireAuth, sharedmw.RequirePermission("admin:monitor"), h.GetMonitor)
	app.Post("/api/v1/attendance/scan", requireAuth, h.EnqueueAttendanceScan)
}

// EnqueueAttendanceScan memvalidasi scan presensi lalu mendorongnya ke Redis queue:attendance:burst.
func (h *Handler) EnqueueAttendanceScan(c *fiber.Ctx) error {
	if h.queue == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"success": false,
			"error": fiber.Map{
				"code":    "QUEUE_UNAVAILABLE",
				"message": "Antrean presensi belum tersedia.",
			},
		})
	}
	var scan domain.AttendanceScan
	if err := c.BodyParser(&scan); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"error": fiber.Map{
				"code":    "INVALID_JSON",
				"message": "Format payload scan presensi tidak valid.",
			},
		})
	}
	if strings.TrimSpace(scan.StudentID) == "" && strings.TrimSpace(scan.NISN) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"error": fiber.Map{
				"code":    "VALIDATION_ERROR",
				"message": "studentId atau nisn wajib diisi.",
			},
		})
	}
	if scan.Timestamp.IsZero() {
		scan.Timestamp = time.Now()
	}
	if scan.Method == "" {
		scan.Method = "QR"
	}
	raw, err := json.Marshal(scan)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"error": fiber.Map{
				"code":    "SERIALIZE_ERROR",
				"message": "Gagal memproses payload scan presensi.",
			},
		})
	}
	if err := h.queue.Push(c.UserContext(), domain.AttendanceBurstQueue, raw); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"error": fiber.Map{
				"code":    "QUEUE_PUSH_ERROR",
				"message": "Gagal mengantrekan scan presensi.",
			},
		})
	}
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"success": true,
		"data": fiber.Map{
			"queued": true,
			"queue":  domain.AttendanceBurstQueue,
		},
	})
}

// GetMonitor membaca moodle_upstream.log secara reverse stream dan mengembalikan metrik JSON.
func (h *Handler) GetMonitor(c *fiber.Ctx) error {
	snapshot, err := logreader.ReadTailMetrics(h.logPath, h.workerMap, 500)
	if err != nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"success": false,
			"error": fiber.Map{
				"code":    "MONITOR_LOG_UNAVAILABLE",
				"message": "Log lalu lintas Moodle belum tersedia atau tidak dapat dibaca.",
			},
		})
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    snapshot,
	})
}

// Metrics menayangkan metrik format Prometheus text/plain.
func (h *Handler) Metrics(c *fiber.Ctx) error {
	h.mu.RLock()
	keys := make([]string, 0, len(h.requestsTotal))
	for k := range h.requestsTotal {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString("# HELP worker_http_requests_total Total permintaan HTTP pada worker-service.\n")
	b.WriteString("# TYPE worker_http_requests_total counter\n")
	for _, k := range keys {
		parts := strings.SplitN(k, "|", 3)
		if len(parts) != 3 {
			continue
		}
		fmt.Fprintf(&b, "worker_http_requests_total{method=%q,path=%q,status=%q} %d\n", parts[0], parts[1], parts[2], h.requestsTotal[k])
	}
	b.WriteString("# HELP process_start_time_seconds Waktu mulai proses dalam epoch detik.\n")
	b.WriteString("# TYPE process_start_time_seconds gauge\n")
	fmt.Fprintf(&b, "process_start_time_seconds %d\n", h.startTimeUnix)
	b.WriteString("# HELP go_goroutines Jumlah goroutine aktif.\n")
	b.WriteString("# TYPE go_goroutines gauge\n")
	fmt.Fprintf(&b, "go_goroutines %d\n", runtime.NumGoroutine())
	h.mu.RUnlock()

	c.Set(fiber.HeaderContentType, "text/plain; version=0.0.4; charset=utf-8")
	return c.SendString(b.String())
}
