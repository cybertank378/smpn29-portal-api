package http

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

var validEventOrganizers = map[string]bool{
	"OSIS":     true,
	"MPK":      true,
	"PASKIBRA": true,
	"PRAMUKA":  true,
	"SCHOOL":   true,
}

var validEventStatuses = map[string]bool{
	"PROPOSED":  true,
	"APPROVED":  true,
	"ONGOING":   true,
	"COMPLETED": true,
	"CANCELLED": true,
}

// StudentEventsRepository mendefinisikan operasi DB kegiatan kesiswaan & dashboard Kesiswaan.
type StudentEventsRepository interface {
	ListStudentEvents(ctx context.Context, organizer, status string) ([]acadpg.StudentEvent, error)
	CreateStudentEvent(ctx context.Context, createdBy string, in acadpg.StudentEvent) (acadpg.StudentEvent, error)
	UpdateStudentEvent(ctx context.Context, id string, in acadpg.StudentEvent) error
	DeleteStudentEvent(ctx context.Context, id string) error
	GetStudentAffairsOverview(ctx context.Context, today string) (acadpg.StudentAffairsOverview, error)
}

func requireStudentEventsMutate() fiber.Handler {
	return func(c *fiber.Ctx) error {
		p, ok := sharedmw.CurrentPrincipal(c)
		if !ok {
			return response.Error(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.")
		}
		if p.HasPermission("students.manage") || p.HasPermission("extracurriculars.manage") || p.HasPermission("*") {
			return c.Next()
		}
		return response.Error(c, fiber.StatusForbidden, "FORBIDDEN", "Memerlukan izin students.manage atau extracurriculars.manage.")
	}
}

// RegisterStudentEventsRoutes mendaftarkan endpoint kegiatan kesiswaan & dashboard Wakasek Kesiswaan.
func RegisterStudentEventsRoutes(app *fiber.App, requireAuth fiber.Handler, repo StudentEventsRepository) {
	sa := app.Group("/api/v1/student-affairs", requireAuth)

	sa.Get("/events", func(c *fiber.Ctx) error {
		items, err := repo.ListStudentEvents(c.UserContext(), strings.TrimSpace(c.Query("organizer")), strings.TrimSpace(c.Query("status")))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_EVENT_LIST_ERROR", "Gagal memuat daftar kegiatan kesiswaan.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	sa.Post("/events", requireStudentEventsMutate(), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var in acadpg.StudentEvent
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data kegiatan kesiswaan tidak valid.")
		}
		in.Title = strings.TrimSpace(in.Title)
		in.Organizer = strings.ToUpper(strings.TrimSpace(in.Organizer))
		in.EventDate = strings.TrimSpace(in.EventDate)
		in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
		if in.Status == "" {
			in.Status = "PROPOSED"
		}
		if in.Title == "" || !isValidISODate(in.EventDate) {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "title dan eventDate (YYYY-MM-DD) wajib diisi.")
		}
		if !validEventOrganizers[in.Organizer] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_ORGANIZER", "organizer harus OSIS, MPK, PASKIBRA, PRAMUKA, atau SCHOOL.")
		}
		if !validEventStatuses[in.Status] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "status kegiatan tidak valid.")
		}
		created, err := repo.CreateStudentEvent(c.UserContext(), p.ID, in)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_EVENT_CREATE_ERROR", "Gagal menyimpan kegiatan kesiswaan.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	sa.Patch("/events/:id", requireStudentEventsMutate(), func(c *fiber.Ctx) error {
		var in acadpg.StudentEvent
		in.BudgetEstimate = -1
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format pembaruan kegiatan tidak valid.")
		}
		in.Title = strings.TrimSpace(in.Title)
		in.Organizer = strings.ToUpper(strings.TrimSpace(in.Organizer))
		in.EventDate = strings.TrimSpace(in.EventDate)
		in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
		if in.Organizer != "" && !validEventOrganizers[in.Organizer] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_ORGANIZER", "organizer harus OSIS, MPK, PASKIBRA, PRAMUKA, atau SCHOOL.")
		}
		if in.Status != "" && !validEventStatuses[in.Status] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "status kegiatan tidak valid.")
		}
		if err := repo.UpdateStudentEvent(c.UserContext(), c.Params("id"), in); err != nil {
			if errors.Is(err, acadpg.ErrStudentEventNotFound) {
				return response.Error(c, fiber.StatusNotFound, "STUDENT_EVENT_NOT_FOUND", "Kegiatan kesiswaan tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_EVENT_UPDATE_ERROR", "Gagal memperbarui kegiatan kesiswaan.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	sa.Delete("/events/:id", requireStudentEventsMutate(), func(c *fiber.Ctx) error {
		if err := repo.DeleteStudentEvent(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, acadpg.ErrStudentEventNotFound) {
				return response.Error(c, fiber.StatusNotFound, "STUDENT_EVENT_NOT_FOUND", "Kegiatan kesiswaan tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_EVENT_DELETE_ERROR", "Gagal menghapus kegiatan kesiswaan.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	sa.Get("/overview", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		ov, err := repo.GetStudentAffairsOverview(c.UserContext(), time.Now().Format("2006-01-02"))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_AFFAIRS_OVERVIEW_ERROR", "Gagal memuat ringkasan dashboard kesiswaan.")
		}
		return response.OK(c, ov)
	})
}
