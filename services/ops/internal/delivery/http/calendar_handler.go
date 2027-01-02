package http

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

const publicCalendarCacheTTL = 5 * time.Minute

// PublicCalendarRepository mendefinisikan query baca kalender publik.
type PublicCalendarRepository interface {
	ListPublicCalendarEvents(ctx context.Context, academicYear string, year, month int, category string) ([]opspg.PublicCalendarEvent, error)
}

// RegisterPublicCalendarRoutes memasang endpoint publik GET /api/v1/public/calendar dengan cache Redis TTL 5 menit.
func RegisterPublicCalendarRoutes(app *fiber.App, repo PublicCalendarRepository, cache domain.CacheStore) {
	app.Get("/api/v1/public/calendar", func(c *fiber.Ctx) error {
		academicYear := strings.TrimSpace(c.Query("academicYear"))
		category := strings.ToUpper(strings.TrimSpace(c.Query("category")))
		year, month := 0, 0
		if raw := strings.TrimSpace(c.Query("year")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 2000 || v > 2100 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_YEAR", "Parameter year tidak valid.")
			}
			year = v
		}
		if raw := strings.TrimSpace(c.Query("month")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 || v > 12 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_MONTH", "Parameter month harus bernilai 1–12.")
			}
			month = v
		}

		cacheKey := fmt.Sprintf("ops:cms:public:calendar:%s:%d:%d:%s", academicYear, year, month, category)
		if cache != nil {
			if raw, found, err := cache.GetBytes(c.UserContext(), cacheKey); err == nil && found {
				var cached []opspg.PublicCalendarEvent
				if json.Unmarshal(raw, &cached) == nil {
					return response.OKWithMeta(c, cached, fiber.Map{"cache": "hit"})
				}
			}
		}

		items, err := repo.ListPublicCalendarEvents(c.UserContext(), academicYear, year, month, category)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "PUBLIC_CALENDAR_ERROR", "Gagal memuat kalender akademik publik.")
		}

		if cache != nil {
			if encoded, marshalErr := json.Marshal(items); marshalErr == nil {
				if setErr := cache.SetBytes(c.UserContext(), cacheKey, encoded, publicCalendarCacheTTL); setErr != nil {
					slog.Warn("gagal menyimpan cache kalender publik", slog.Any("error", setErr))
				}
			}
		}
		return response.OKWithMeta(c, items, fiber.Map{"cache": "miss"})
	})
}
