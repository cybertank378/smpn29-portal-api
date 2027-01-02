package http

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

var validDisciplineActionTypes = map[string]bool{
	"SP1":         true,
	"SP2":         true,
	"SP3":         true,
	"PARENT_CALL": true,
	"SUSPENSION":  true,
}

var validDisciplineActionStatuses = map[string]bool{
	"ISSUED":    true,
	"DELIVERED": true,
	"RESOLVED":  true,
}

// DisciplineActionsRepository mendefinisikan operasi DB tindak lanjut kedisiplinan.
type DisciplineActionsRepository interface {
	GetDisciplineWatchlist(ctx context.Context, minPoints int) ([]acadpg.DisciplineWatchlistItem, error)
	ListDisciplineActions(ctx context.Context, studentProfileID, actionType, status string) ([]acadpg.DisciplineAction, error)
	CreateDisciplineAction(ctx context.Context, issuedBy string, in acadpg.DisciplineAction) (acadpg.DisciplineAction, error)
	UpdateDisciplineAction(ctx context.Context, id, status string, resolutionNotes *string) error
}

// RegisterDisciplineActionsRoutes mendaftarkan endpoint SP1-SP3 & panggilan orang tua Wakasek Kesiswaan.
func RegisterDisciplineActionsRoutes(app *fiber.App, requireAuth fiber.Handler, repo DisciplineActionsRepository) {
	sa := app.Group("/api/v1/student-affairs", requireAuth, sharedmw.RequirePermission("discipline.manage"))

	sa.Get("/discipline-points/watchlist", func(c *fiber.Ctx) error {
		minPoints := 50
		if raw := strings.TrimSpace(c.Query("minPoints")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_MIN_POINTS", "Parameter minPoints harus bilangan bulat positif.")
			}
			minPoints = v
		}
		items, err := repo.GetDisciplineWatchlist(c.UserContext(), minPoints)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "WATCHLIST_ERROR", "Gagal memuat watchlist kedisiplinan.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items), "minPoints": minPoints})
	})

	sa.Get("/discipline-actions", func(c *fiber.Ctx) error {
		actionType := strings.ToUpper(strings.TrimSpace(c.Query("actionType")))
		if actionType != "" && !validDisciplineActionTypes[actionType] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_ACTION_TYPE", "actionType harus SP1, SP2, SP3, PARENT_CALL, atau SUSPENSION.")
		}
		status := strings.ToUpper(strings.TrimSpace(c.Query("status")))
		if status != "" && !validDisciplineActionStatuses[status] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "status harus ISSUED, DELIVERED, atau RESOLVED.")
		}
		items, err := repo.ListDisciplineActions(c.UserContext(), strings.TrimSpace(c.Query("studentProfileId")), actionType, status)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "DISCIPLINE_ACTION_LIST_ERROR", "Gagal memuat daftar tindak lanjut kedisiplinan.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	sa.Post("/discipline-actions", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var in acadpg.DisciplineAction
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data tindak lanjut kedisiplinan tidak valid.")
		}
		in.StudentProfileID = strings.TrimSpace(in.StudentProfileID)
		in.ActionType = strings.ToUpper(strings.TrimSpace(in.ActionType))
		in.Reason = strings.TrimSpace(in.Reason)
		if in.StudentProfileID == "" || in.Reason == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "studentProfileId dan reason wajib diisi.")
		}
		if !validDisciplineActionTypes[in.ActionType] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_ACTION_TYPE", "actionType harus SP1, SP2, SP3, PARENT_CALL, atau SUSPENSION.")
		}
		if in.ScheduledDate != nil && strings.TrimSpace(*in.ScheduledDate) != "" && !isValidISODate(strings.TrimSpace(*in.ScheduledDate)) {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Format scheduledDate harus YYYY-MM-DD.")
		}
		created, err := repo.CreateDisciplineAction(c.UserContext(), p.ID, in)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "DISCIPLINE_ACTION_CREATE_ERROR", "Gagal menerbitkan tindak lanjut kedisiplinan.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	sa.Patch("/discipline-actions/:id", func(c *fiber.Ctx) error {
		var body struct {
			Status          string  `json:"status"`
			ResolutionNotes *string `json:"resolutionNotes"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format pembaruan tindak lanjut tidak valid.")
		}
		status := strings.ToUpper(strings.TrimSpace(body.Status))
		if !validDisciplineActionStatuses[status] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "status harus ISSUED, DELIVERED, atau RESOLVED.")
		}
		if err := repo.UpdateDisciplineAction(c.UserContext(), c.Params("id"), status, body.ResolutionNotes); err != nil {
			if errors.Is(err, acadpg.ErrDisciplineActionNotFound) {
				return response.Error(c, fiber.StatusNotFound, "DISCIPLINE_ACTION_NOT_FOUND", "Tindak lanjut kedisiplinan tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "DISCIPLINE_ACTION_UPDATE_ERROR", "Gagal memperbarui tindak lanjut kedisiplinan.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "status": status, "updated": true})
	})
}
