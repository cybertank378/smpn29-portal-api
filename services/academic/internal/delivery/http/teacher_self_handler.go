package http

import (
	"context"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// TeacherSelfRepository mendefinisikan query informasi mengajar mandiri guru berbasis p.ID.
type TeacherSelfRepository interface {
	GetTeacherProfileByUserID(ctx context.Context, userID string) (acadpg.TeacherProfile, error)
	ListTeacherSchedulesByUserID(ctx context.Context, teacherID string, dayOfWeek int, academicYear string, semester int) ([]domain.ScheduleItem, error)
	ListTeacherClassesByUserID(ctx context.Context, teacherID string) ([]acadpg.TeacherClassAssignment, error)
	IsTeacherAssignedToClass(ctx context.Context, teacherID, classID string) (bool, error)
	ListClassActiveStudents(ctx context.Context, classID string) ([]domain.HomeroomStudent, error)
}

// RegisterTeacherSelfRoutes mendaftarkan endpoint profil GTK, jadwal mingguan, daftar kelas, dan daftar siswa kelas yang diampu guru.
func RegisterTeacherSelfRoutes(app *fiber.App, requireAuth fiber.Handler, repo TeacherSelfRepository) {
	teacher := app.Group("/api/v1/teacher", requireAuth)

	teacher.Get("/profile", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		profile, err := repo.GetTeacherProfileByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "TEACHER_PROFILE_NOT_FOUND", "Profil GTK guru tidak ditemukan atau belum tertaut pada akun ini.")
		}
		return response.OK(c, profile)
	})

	teacher.Get("/schedules", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		dayOfWeek := 0
		if raw := strings.TrimSpace(c.Query("dayOfWeek")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 || v > 7 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_DAY_OF_WEEK", "Parameter dayOfWeek harus bernilai 1–7.")
			}
			dayOfWeek = v
		}
		academicYear := strings.TrimSpace(c.Query("academicYear"))
		semester := 0
		if raw := strings.TrimSpace(c.Query("semester")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || (v != 1 && v != 2) {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "Parameter semester harus bernilai 1 atau 2.")
			}
			semester = v
		}

		items, err := repo.ListTeacherSchedulesByUserID(c.UserContext(), p.ID, dayOfWeek, academicYear, semester)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_SCHEDULES_ERROR", "Gagal memuat jadwal mengajar mingguan guru.")
		}
		return response.OKWithMeta(c, items, fiber.Map{
			"total":        len(items),
			"dayOfWeek":    dayOfWeek,
			"academicYear": academicYear,
			"semester":     semester,
		})
	})

	teacher.Get("/classes", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		items, err := repo.ListTeacherClassesByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_CLASSES_ERROR", "Gagal memuat daftar kelas yang diampu guru.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	teacher.Get("/classes/:classId/students", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		classID := strings.TrimSpace(c.Params("classId"))
		if !p.HasPermission("*") && !p.HasPermission("class.all") {
			assigned, err := repo.IsTeacherAssignedToClass(c.UserContext(), p.ID, classID)
			if err != nil {
				return response.Error(c, fiber.StatusInternalServerError, "TEACHER_CLASS_VERIFY_ERROR", "Gagal memverifikasi penugasan mengajar guru.")
			}
			if !assigned {
				return response.Error(c, fiber.StatusForbidden, "FORBIDDEN_CLASS_ACCESS", "Anda tidak memiliki penugasan mengajar pada kelas ini.")
			}
		}

		items, err := repo.ListClassActiveStudents(c.UserContext(), classID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CLASS_STUDENTS_ERROR", "Gagal memuat daftar siswa aktif kelas.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items), "classId": classID})
	})
}
