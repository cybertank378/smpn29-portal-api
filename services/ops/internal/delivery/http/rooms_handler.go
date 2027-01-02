package http

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

const masterRoomsCacheKey = "master:rooms:active"

var validRoomTypes = map[string]bool{
	"CLASSROOM": true,
	"LAB":       true,
	"HALL":      true,
	"OFFICE":    true,
	"FIELD":     true,
	"OTHER":     true,
}

// RoomsRepository mendefinisikan kontrak persistence untuk Master Data ruangan & lab.
type RoomsRepository interface {
	ListRooms(ctx context.Context, roomType string, activeOnly bool) ([]opspg.RoomRecord, error)
	CreateRoom(ctx context.Context, actorID string, input opspg.RoomRecord) (opspg.RoomRecord, error)
	UpdateRoom(ctx context.Context, id, actorID string, input opspg.RoomRecord) (opspg.RoomRecord, error)
	DeleteRoom(ctx context.Context, id string) error
}

// RegisterRoomsRoutes mendaftarkan endpoint CRUD Master Data ruangan & laboratorium.
func RegisterRoomsRoutes(app *fiber.App, requireAuth fiber.Handler, repo RoomsRepository, cache domain.CacheStore) {
	fac := app.Group("/api/v1/facilities", requireAuth)
	manage := sharedmw.RequirePermission("facilities.manage")

	invalidate := func(ctx context.Context) {
		if inv, ok := cache.(domain.CacheInvalidator); ok && inv != nil {
			if err := inv.DeleteKey(ctx, masterRoomsCacheKey); err != nil {
				slog.Warn("gagal invalidasi cache master ruang", slog.Any("error", err))
			}
		}
	}

	fac.Get("/rooms", func(c *fiber.Ctx) error {
		activeOnly := strings.EqualFold(c.Query("activeOnly"), "true")
		items, err := repo.ListRooms(c.UserContext(), c.Query("roomType"), activeOnly)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "ROOM_LIST_ERROR", "Gagal memuat daftar ruangan.")
		}
		return response.OK(c, items)
	})

	fac.Post("/rooms", manage, func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body opspg.RoomRecord
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data ruangan tidak valid.")
		}
		body.Code = strings.ToUpper(strings.TrimSpace(body.Code))
		body.Name = strings.TrimSpace(body.Name)
		body.RoomType = strings.ToUpper(strings.TrimSpace(body.RoomType))
		if body.RoomType == "" {
			body.RoomType = "CLASSROOM"
		}
		if body.Code == "" || body.Name == "" || !validRoomTypes[body.RoomType] {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "code, name, dan roomType (CLASSROOM|LAB|HALL|OFFICE|FIELD|OTHER) wajib valid.")
		}
		if body.Capacity != nil && *body.Capacity <= 0 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "capacity harus lebih besar dari 0.")
		}
		if !body.IsActive {
			body.IsActive = true
		}
		created, err := repo.CreateRoom(c.UserContext(), p.ID, body)
		if err != nil {
			if errors.Is(err, opspg.ErrDuplicateCode) {
				return response.Error(c, fiber.StatusConflict, "DUPLICATE_ROOM_CODE", "Kode ruangan sudah terdaftar.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "ROOM_CREATE_ERROR", "Gagal menambahkan ruangan.")
		}
		invalidate(c.UserContext())
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	fac.Patch("/rooms/:id", manage, func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body opspg.RoomRecord
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data ruangan tidak valid.")
		}
		body.Code = strings.ToUpper(strings.TrimSpace(body.Code))
		body.Name = strings.TrimSpace(body.Name)
		body.RoomType = strings.ToUpper(strings.TrimSpace(body.RoomType))
		if body.Code == "" || body.Name == "" || !validRoomTypes[body.RoomType] {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "code, name, dan roomType wajib valid.")
		}
		updated, err := repo.UpdateRoom(c.UserContext(), c.Params("id"), p.ID, body)
		if err != nil {
			if errors.Is(err, opspg.ErrDuplicateCode) {
				return response.Error(c, fiber.StatusConflict, "DUPLICATE_ROOM_CODE", "Kode ruangan sudah terdaftar.")
			}
			return response.Error(c, fiber.StatusNotFound, "ROOM_NOT_FOUND", "Ruangan tidak ditemukan.")
		}
		invalidate(c.UserContext())
		return response.OK(c, updated)
	})

	fac.Delete("/rooms/:id", manage, func(c *fiber.Ctx) error {
		if err := repo.DeleteRoom(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, opspg.ErrMasterInUse) {
				return response.Error(c, fiber.StatusConflict, "ROOM_IN_USE", "Ruangan tidak dapat dihapus karena masih digunakan oleh data jadwal, booking, aset, atau tiket.")
			}
			return response.Error(c, fiber.StatusNotFound, "ROOM_NOT_FOUND", "Ruangan tidak ditemukan.")
		}
		invalidate(c.UserContext())
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})
}
