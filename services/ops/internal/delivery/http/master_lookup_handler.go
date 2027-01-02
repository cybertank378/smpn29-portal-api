package http

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

const (
	opsLookupTTL           = 10 * time.Minute
	masterTeachersCacheKey = "master:teachers:active"
)

// OpsLookupRepository mendefinisikan operasi lookup ringan lintas role di ops-service.
type OpsLookupRepository interface {
	ListRooms(ctx context.Context, roomType string, activeOnly bool) ([]opspg.RoomRecord, error)
	ListTeachersLookup(ctx context.Context, search string) ([]opspg.LookupTeacher, error)
	ListStudentsLookup(ctx context.Context, search, classID string) ([]opspg.LookupStudent, error)
}

// RegisterMasterLookupRoutes mendaftarkan endpoint GET /api/v1/master/* milik ops-service dengan cache Redis.
func RegisterMasterLookupRoutes(app *fiber.App, requireAuth fiber.Handler, repo OpsLookupRepository, cache domain.CacheStore) {
	master := app.Group("/api/v1/master", requireAuth)

	master.Get("/rooms", func(c *fiber.Ctx) error {
		roomType := strings.ToUpper(strings.TrimSpace(c.Query("roomType")))
		if roomType == "" && cache != nil {
			if raw, hit, err := cache.GetBytes(c.UserContext(), masterRoomsCacheKey); err == nil && hit {
				var cached []opspg.RoomRecord
				if json.Unmarshal(raw, &cached) == nil {
					return response.Success(c, fiber.StatusOK, cached, fiber.Map{"cache": "hit"})
				}
			}
		}
		items, err := repo.ListRooms(c.UserContext(), roomType, true)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "ROOM_LOOKUP_ERROR", "Gagal memuat lookup ruangan.")
		}
		if roomType == "" && cache != nil {
			if b, err := json.Marshal(items); err == nil {
				_ = cache.SetBytes(c.UserContext(), masterRoomsCacheKey, b, opsLookupTTL)
			}
		}
		return response.Success(c, fiber.StatusOK, items, fiber.Map{"cache": "miss"})
	})

	master.Get("/teachers", func(c *fiber.Ctx) error {
		search := strings.TrimSpace(c.Query("search"))
		if search == "" && cache != nil {
			if raw, hit, err := cache.GetBytes(c.UserContext(), masterTeachersCacheKey); err == nil && hit {
				var cached []opspg.LookupTeacher
				if json.Unmarshal(raw, &cached) == nil {
					return response.Success(c, fiber.StatusOK, cached, fiber.Map{"cache": "hit"})
				}
			}
		}
		items, err := repo.ListTeachersLookup(c.UserContext(), search)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_LOOKUP_ERROR", "Gagal memuat lookup guru.")
		}
		if search == "" && cache != nil {
			if b, err := json.Marshal(items); err == nil {
				_ = cache.SetBytes(c.UserContext(), masterTeachersCacheKey, b, opsLookupTTL)
			}
		}
		return response.Success(c, fiber.StatusOK, items, fiber.Map{"cache": "miss"})
	})

	master.Get("/students", func(c *fiber.Ctx) error {
		items, err := repo.ListStudentsLookup(c.UserContext(), c.Query("search"), c.Query("classId"))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_LOOKUP_ERROR", "Gagal memuat lookup siswa.")
		}
		return response.OK(c, items)
	})
}
