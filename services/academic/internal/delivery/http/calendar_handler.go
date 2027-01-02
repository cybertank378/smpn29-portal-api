package http

import (
	"context"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

var validCalendarCategories = map[string]bool{
	"HOLIDAY":      true,
	"EXAM":         true,
	"SCHOOL_EVENT": true,
	"REPORT_CARD":  true,
}

// CalendarRepository mendefinisikan operasi persistence Kalender Akademik & Hari Libur.
type CalendarRepository interface {
	ListCalendarEvents(ctx context.Context, academicYear string, year, month int, category string) ([]acadpg.CalendarEvent, error)
	CreateCalendarEvent(ctx context.Context, createdBy string, input acadpg.CalendarEvent) (acadpg.CalendarEvent, error)
	UpdateCalendarEvent(ctx context.Context, id string, input acadpg.CalendarEvent) (acadpg.CalendarEvent, error)
	DeleteCalendarEvent(ctx context.Context, id string) error
}

// RegisterCalendarRoutes mendaftarkan endpoint CRUD /api/v1/curriculum/calendar.
func RegisterCalendarRoutes(app *fiber.App, requireAuth fiber.Handler, repo CalendarRepository) {
	curr := app.Group("/api/v1/curriculum", requireAuth)
	manage := sharedmw.RequirePermission("curriculum.manage")

	curr.Get("/calendar", func(c *fiber.Ctx) error {
		year, month, ok := parseYearMonthFilter(c)
		if !ok {
			return nil
		}
		category := strings.ToUpper(strings.TrimSpace(c.Query("category")))
		if category != "" && !validCalendarCategories[category] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_CATEGORY", "category harus HOLIDAY, EXAM, SCHOOL_EVENT, atau REPORT_CARD.")
		}
		items, err := repo.ListCalendarEvents(c.UserContext(), c.Query("academicYear"), year, month, category)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CALENDAR_LIST_ERROR", "Gagal memuat kalender akademik.")
		}
		return response.OK(c, items)
	})

	curr.Post("/calendar", manage, func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body acadpg.CalendarEvent
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format agenda kalender tidak valid.")
		}
		body.Category = strings.ToUpper(strings.TrimSpace(body.Category))
		if strings.TrimSpace(body.AcademicYear) == "" || strings.TrimSpace(body.Title) == "" || body.StartDate == "" || body.EndDate == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "academicYear, title, startDate, dan endDate wajib diisi.")
		}
		if !validCalendarCategories[body.Category] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_CATEGORY", "category harus HOLIDAY, EXAM, SCHOOL_EVENT, atau REPORT_CARD.")
		}
		created, err := repo.CreateCalendarEvent(c.UserContext(), p.ID, body)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CALENDAR_CREATE_ERROR", "Gagal menyimpan agenda kalender.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	curr.Patch("/calendar/:id", manage, func(c *fiber.Ctx) error {
		var body acadpg.CalendarEvent
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format agenda kalender tidak valid.")
		}
		body.Category = strings.ToUpper(strings.TrimSpace(body.Category))
		if strings.TrimSpace(body.AcademicYear) == "" || strings.TrimSpace(body.Title) == "" || body.StartDate == "" || body.EndDate == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "academicYear, title, startDate, dan endDate wajib diisi.")
		}
		if !validCalendarCategories[body.Category] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_CATEGORY", "category harus HOLIDAY, EXAM, SCHOOL_EVENT, atau REPORT_CARD.")
		}
		updated, err := repo.UpdateCalendarEvent(c.UserContext(), c.Params("id"), body)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "CALENDAR_NOT_FOUND", "Agenda kalender tidak ditemukan atau gagal diperbarui.")
		}
		return response.OK(c, updated)
	})

	curr.Delete("/calendar/:id", manage, func(c *fiber.Ctx) error {
		if err := repo.DeleteCalendarEvent(c.UserContext(), c.Params("id")); err != nil {
			return response.Error(c, fiber.StatusNotFound, "CALENDAR_NOT_FOUND", "Agenda kalender tidak ditemukan.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})
}
