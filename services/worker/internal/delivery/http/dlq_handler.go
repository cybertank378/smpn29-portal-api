package http

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	goredis "github.com/redis/go-redis/v9"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/domain"
)

// RegisterDLQRoutes memasang endpoint monitoring & retry manual Dead-Letter Queue khusus ADMIN.
func RegisterDLQRoutes(app *fiber.App, requireAuth fiber.Handler, rdb *goredis.Client) {
	admin := app.Group("/api/v1/admin", requireAuth, sharedmw.RequirePermission("admin.manage"))

	admin.Get("/dlq", func(c *fiber.Ctx) error {
		if rdb == nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"success": false,
				"error":   fiber.Map{"code": "REDIS_UNAVAILABLE", "message": "Koneksi Redis tidak tersedia."},
			})
		}
		ctx := c.UserContext()
		keys := []string{
			domain.AttendanceBurstQueue,
			domain.AttendanceDLQ,
			domain.AsyncJobsQueue,
			domain.AsyncJobsDLQ,
		}
		lengths := make(map[string]int64, len(keys))
		for _, k := range keys {
			n, err := rdb.LLen(ctx, k).Result()
			if err != nil {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
					"success": false,
					"error":   fiber.Map{"code": "DLQ_READ_ERROR", "message": "Gagal membaca status antrean DLQ."},
				})
			}
			lengths[k] = n
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": lengths})
	})

	admin.Post("/dlq/retry", func(c *fiber.Ctx) error {
		if rdb == nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"success": false,
				"error":   fiber.Map{"code": "REDIS_UNAVAILABLE", "message": "Koneksi Redis tidak tersedia."},
			})
		}
		var body struct {
			Queue string `json:"queue"` // "attendance" | "jobs"
			Limit int    `json:"limit"`
		}
		if err := c.BodyParser(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   fiber.Map{"code": "INVALID_JSON", "message": "Format permintaan retry DLQ tidak valid."},
			})
		}
		if body.Limit <= 0 || body.Limit > 500 {
			body.Limit = 100
		}
		var src, dst string
		switch body.Queue {
		case "attendance":
			src, dst = domain.AttendanceDLQ, domain.AttendanceBurstQueue
		case "jobs":
			src, dst = domain.AsyncJobsDLQ, domain.AsyncJobsQueue
		default:
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   fiber.Map{"code": "INVALID_QUEUE", "message": "Queue harus 'attendance' atau 'jobs'."},
			})
		}

		ctx := c.UserContext()
		moved := 0
		for range body.Limit {
			item, err := rdb.LPop(ctx, src).Result()
			if err != nil {
				if errors.Is(err, goredis.Nil) {
					break
				}
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
					"success": false,
					"error":   fiber.Map{"code": "DLQ_RETRY_ERROR", "message": "Gagal memindahkan item dari DLQ."},
				})
			}
			if pushErr := rdb.RPush(ctx, dst, item).Err(); pushErr != nil {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
					"success": false,
					"error":   fiber.Map{"code": "DLQ_RETRY_ERROR", "message": "Gagal mengantrekan ulang item."},
				})
			}
			moved++
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"success": true,
			"data":    fiber.Map{"source": src, "target": dst, "moved": moved},
		})
	})
}
