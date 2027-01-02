package http

import (
	"context"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// TeacherCharacterRepository mendefinisikan operasi catatan poin kedisiplinan dan rujukan BK oleh guru.
// TIDAK pernah memuat atau mengekspos isi tabel counseling_logs (catatan konseling privat BK).
type TeacherCharacterRepository interface {
	ListTeacherDisciplinePoints(ctx context.Context, recordedBy, studentProfileID, pointType string) ([]domain.DisciplinePoint, error)
	CreateDisciplinePoint(ctx context.Context, recordedBy string, input domain.DisciplinePoint) (domain.DisciplinePoint, error)
	ListTeacherCounselingReferrals(ctx context.Context, referredBy string) ([]acadpg.CounselingReferral, error)
	CreateTeacherCounselingReferral(ctx context.Context, referredBy, studentProfileID, reason, urgency string) (acadpg.CounselingReferral, error)
}

// RegisterTeacherCharacterRoutes mendaftarkan endpoint poin kedisiplinan dan rujukan BK guru (scoped ke p.ID).
func RegisterTeacherCharacterRoutes(app *fiber.App, requireAuth fiber.Handler, repo TeacherCharacterRepository) {
	teacher := app.Group("/api/v1/teacher", requireAuth)

	teacher.Get("/discipline-points", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		pointType := strings.ToUpper(strings.TrimSpace(c.Query("pointType")))
		if pointType != "" && pointType != "VIOLATION" && pointType != "MERIT" {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_POINT_TYPE", "Parameter pointType harus VIOLATION atau MERIT.")
		}
		items, err := repo.ListTeacherDisciplinePoints(c.UserContext(), p.ID, strings.TrimSpace(c.Query("studentProfileId")), pointType)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_DISCIPLINE_LIST_ERROR", "Gagal memuat catatan poin kedisiplinan guru.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	teacher.Post("/discipline-points", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var input domain.DisciplinePoint
		if err := c.BodyParser(&input); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data poin kedisiplinan tidak valid.")
		}
		input.StudentProfileID = strings.TrimSpace(input.StudentProfileID)
		input.PointType = strings.ToUpper(strings.TrimSpace(input.PointType))
		input.Category = strings.TrimSpace(input.Category)
		input.Description = strings.TrimSpace(input.Description)
		input.OccurredOn = strings.TrimSpace(input.OccurredOn)

		if input.StudentProfileID == "" || input.Category == "" || !isValidISODate(input.OccurredOn) || input.Points <= 0 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "studentProfileId, category, occurredOn (YYYY-MM-DD), dan points > 0 wajib diisi.")
		}
		if input.PointType != "VIOLATION" && input.PointType != "MERIT" {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_POINT_TYPE", "pointType harus VIOLATION atau MERIT.")
		}

		created, err := repo.CreateDisciplinePoint(c.UserContext(), p.ID, input)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_DISCIPLINE_CREATE_ERROR", "Gagal menyimpan catatan poin kedisiplinan.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	teacher.Get("/counseling-referrals", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		items, err := repo.ListTeacherCounselingReferrals(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_REFERRAL_LIST_ERROR", "Gagal memuat daftar rujukan BK guru.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	teacher.Post("/counseling-referrals", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			StudentProfileID string `json:"studentProfileId"`
			Reason           string `json:"reason"`
			Urgency          string `json:"urgency"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data rujukan BK tidak valid.")
		}
		body.StudentProfileID = strings.TrimSpace(body.StudentProfileID)
		body.Reason = strings.TrimSpace(body.Reason)
		body.Urgency = strings.ToUpper(strings.TrimSpace(body.Urgency))
		if body.Urgency == "" {
			body.Urgency = "MEDIUM"
		}
		if body.StudentProfileID == "" || body.Reason == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "studentProfileId dan reason wajib diisi.")
		}
		if body.Urgency != "LOW" && body.Urgency != "MEDIUM" && body.Urgency != "HIGH" {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_URGENCY", "urgency harus LOW, MEDIUM, atau HIGH.")
		}

		created, err := repo.CreateTeacherCounselingReferral(c.UserContext(), p.ID, body.StudentProfileID, body.Reason, body.Urgency)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_REFERRAL_CREATE_ERROR", "Gagal menyimpan rujukan BK.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})
}
