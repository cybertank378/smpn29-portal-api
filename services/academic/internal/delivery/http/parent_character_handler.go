package http

import (
	"context"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// ParentCharacterRepository mendefinisikan query pemantauan karakter & kegiatan anak bagi Orang Tua.
type ParentCharacterRepository interface {
	IsParentOfStudent(ctx context.Context, parentUserID, studentProfileID string) (bool, error)
	ListChildDisciplinePoints(ctx context.Context, studentProfileID string) ([]domain.DisciplinePoint, int64, int64, error)
	ListChildAchievements(ctx context.Context, studentProfileID string) ([]acadpg.StudentAchievement, error)
	ListChildExtracurriculars(ctx context.Context, studentProfileID string) ([]acadpg.ChildExtracurricular, error)
	GetChildEWSStatus(ctx context.Context, studentProfileID string) (acadpg.ChildEWSStatus, error)
}

// RegisterParentCharacterRoutes memasang endpoint karakter & kegiatan anak di grup /api/v1/parent.
func RegisterParentCharacterRoutes(app *fiber.App, requireAuth fiber.Handler, repo ParentCharacterRepository) {
	parent := app.Group("/api/v1/parent", requireAuth)

	checkAccess := func(c *fiber.Ctx, parentID, studentID string) bool {
		linked, err := repo.IsParentOfStudent(c.UserContext(), parentID, studentID)
		if err != nil {
			_ = response.Error(c, fiber.StatusInternalServerError, "PARENT_VERIFY_ERROR", "Gagal memverifikasi relasi orang tua-anak.")
			return false
		}
		if !linked {
			_ = response.Error(c, fiber.StatusForbidden, "FORBIDDEN_CHILD_ACCESS", "Anda tidak memiliki akses ke data siswa ini.")
			return false
		}
		return true
	}

	parent.Get("/children/:studentId/discipline-points", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID := c.Params("studentId")
		if !checkAccess(c, p.ID, studentID) {
			return nil
		}
		items, meritTotal, violationTotal, err := repo.ListChildDisciplinePoints(c.UserContext(), studentID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CHILD_DISCIPLINE_ERROR", "Gagal memuat poin kedisiplinan anak.")
		}
		return response.OKWithMeta(c, items, fiber.Map{
			"meritPoints":     meritTotal,
			"violationPoints": violationTotal,
			"netPoints":       meritTotal - violationTotal,
		})
	})

	parent.Get("/children/:studentId/achievements", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID := c.Params("studentId")
		if !checkAccess(c, p.ID, studentID) {
			return nil
		}
		items, err := repo.ListChildAchievements(c.UserContext(), studentID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CHILD_ACHIEVEMENTS_ERROR", "Gagal memuat daftar prestasi anak.")
		}
		return response.OK(c, items)
	})

	parent.Get("/children/:studentId/extracurriculars", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID := c.Params("studentId")
		if !checkAccess(c, p.ID, studentID) {
			return nil
		}
		items, err := repo.ListChildExtracurriculars(c.UserContext(), studentID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CHILD_EXTRACURRICULARS_ERROR", "Gagal memuat ekstrakurikuler anak.")
		}
		return response.OK(c, items)
	})

	// ATURAN PRIVASI KETAT: hanya mengembalikan ringkasan EWS & rujukan, TANPA isi counseling_logs!
	parent.Get("/children/:studentId/ews", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID := c.Params("studentId")
		if !checkAccess(c, p.ID, studentID) {
			return nil
		}
		ews, err := repo.GetChildEWSStatus(c.UserContext(), studentID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CHILD_EWS_ERROR", "Gagal memuat status peringatan dini anak.")
		}
		return response.OK(c, ews)
	})
}
