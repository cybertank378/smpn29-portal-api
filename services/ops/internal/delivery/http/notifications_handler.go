package http

import (
	"context"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

// NotificationsRepository mendefinisikan operasi DB Pusat Notifikasi In-App.
type NotificationsRepository interface {
	ListNotifications(ctx context.Context, userID string, unreadOnly bool, p domain.Pagination) ([]opspg.NotificationRecord, int, int, error)
	MarkNotificationRead(ctx context.Context, id, userID string) error
	MarkAllNotificationsRead(ctx context.Context, userID string) (int64, error)
}

// RegisterNotificationsRoutes memasang endpoint /api/v1/notifications/* (scoped ke user aktif).
func RegisterNotificationsRoutes(app *fiber.App, requireAuth fiber.Handler, repo NotificationsRepository) {
	group := app.Group("/api/v1/notifications", requireAuth)

	group.Get("/", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		pg := parsePagination(c)
		unreadOnly := strings.EqualFold(c.Query("unreadOnly"), "true")

		items, total, unreadCount, err := repo.ListNotifications(c.UserContext(), p.ID, unreadOnly, pg)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "NOTIFICATION_LIST_ERROR", "Gagal memuat daftar notifikasi.")
		}
		return response.OKWithMeta(c, items, fiber.Map{
			"page":        pg.Page,
			"limit":       pg.Limit,
			"total":       total,
			"unreadCount": unreadCount,
		})
	})

	// Didaftarkan sebelum /:id/read agar "read-all" tidak tertangkap sebagai :id
	group.Patch("/read-all", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		updated, err := repo.MarkAllNotificationsRead(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "NOTIFICATION_READ_ALL_ERROR", "Gagal menandai semua notifikasi sudah dibaca.")
		}
		return response.OK(c, fiber.Map{"updated": updated})
	})

	group.Patch("/:id/read", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		if err := repo.MarkNotificationRead(c.UserContext(), c.Params("id"), p.ID); err != nil {
			return response.Error(c, fiber.StatusNotFound, "NOTIFICATION_NOT_FOUND", "Notifikasi tidak ditemukan atau bukan milik Anda.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "isRead": true})
	})
}
