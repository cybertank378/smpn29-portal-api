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

// TeachingAssignmentsRepository mendefinisikan operasi DB SK Mengajar & rekap beban JP.
type TeachingAssignmentsRepository interface {
	ListTeachingAssignments(ctx context.Context, academicYear string, semester int, teacherID, classID string) ([]acadpg.TeachingAssignment, error)
	CreateTeachingAssignment(ctx context.Context, in acadpg.TeachingAssignment) (acadpg.TeachingAssignment, error)
	UpdateTeachingAssignment(ctx context.Context, id, teacherID string, weeklyHours int) error
	DeleteTeachingAssignment(ctx context.Context, id string) error
	GetTeacherWorkloads(ctx context.Context, academicYear string, semester int) ([]acadpg.TeacherWorkloadSummary, error)
}

// RegisterTeachingAssignmentsRoutes mendaftarkan endpoint SK Mengajar & monitoring beban JP untuk Wakasek Kurikulum.
func RegisterTeachingAssignmentsRoutes(app *fiber.App, requireAuth fiber.Handler, repo TeachingAssignmentsRepository) {
	curr := app.Group("/api/v1/curriculum", requireAuth, sharedmw.RequirePermission("curriculum.manage"))

	curr.Get("/teaching-assignments", func(c *fiber.Ctx) error {
		semester := 0
		if raw := strings.TrimSpace(c.Query("semester")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || (v != 1 && v != 2) {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "Parameter semester harus bernilai 1 atau 2.")
			}
			semester = v
		}
		items, err := repo.ListTeachingAssignments(
			c.UserContext(),
			strings.TrimSpace(c.Query("academicYear")),
			semester,
			strings.TrimSpace(c.Query("teacherId")),
			strings.TrimSpace(c.Query("classId")),
		)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHING_ASSIGNMENT_LIST_ERROR", "Gagal memuat daftar penugasan mengajar.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	curr.Post("/teaching-assignments", func(c *fiber.Ctx) error {
		var in acadpg.TeachingAssignment
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data penugasan mengajar tidak valid.")
		}
		in.AcademicYear = strings.TrimSpace(in.AcademicYear)
		in.TeacherID = strings.TrimSpace(in.TeacherID)
		in.SubjectID = strings.TrimSpace(in.SubjectID)
		in.ClassID = strings.TrimSpace(in.ClassID)
		if in.AcademicYear == "" || in.TeacherID == "" || in.SubjectID == "" || in.ClassID == "" || (in.Semester != 1 && in.Semester != 2) || in.WeeklyHours <= 0 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "academicYear, semester (1/2), teacherId, subjectId, classId, dan weeklyHours > 0 wajib diisi.")
		}
		created, err := repo.CreateTeachingAssignment(c.UserContext(), in)
		if err != nil {
			if errors.Is(err, acadpg.ErrTeachingAssignmentDuplicate) {
				return response.Error(c, fiber.StatusConflict, "TEACHING_ASSIGNMENT_DUPLICATE", "Mata pelajaran pada kelas tersebut sudah memiliki guru pengampu.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "TEACHING_ASSIGNMENT_CREATE_ERROR", "Gagal menyimpan penugasan mengajar.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	curr.Patch("/teaching-assignments/:id", func(c *fiber.Ctx) error {
		var body struct {
			TeacherID   string `json:"teacherId"`
			WeeklyHours int    `json:"weeklyHours"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format pembaruan penugasan mengajar tidak valid.")
		}
		if strings.TrimSpace(body.TeacherID) == "" && body.WeeklyHours <= 0 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Isi teacherId atau weeklyHours > 0.")
		}
		if err := repo.UpdateTeachingAssignment(c.UserContext(), c.Params("id"), body.TeacherID, body.WeeklyHours); err != nil {
			if errors.Is(err, acadpg.ErrTeachingAssignmentNotFound) {
				return response.Error(c, fiber.StatusNotFound, "TEACHING_ASSIGNMENT_NOT_FOUND", "Penugasan mengajar tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "TEACHING_ASSIGNMENT_UPDATE_ERROR", "Gagal memperbarui penugasan mengajar.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	curr.Delete("/teaching-assignments/:id", func(c *fiber.Ctx) error {
		if err := repo.DeleteTeachingAssignment(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, acadpg.ErrTeachingAssignmentNotFound) {
				return response.Error(c, fiber.StatusNotFound, "TEACHING_ASSIGNMENT_NOT_FOUND", "Penugasan mengajar tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "TEACHING_ASSIGNMENT_DELETE_ERROR", "Gagal menghapus penugasan mengajar.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	curr.Get("/teacher-workloads", func(c *fiber.Ctx) error {
		semester := 0
		if raw := strings.TrimSpace(c.Query("semester")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || (v != 1 && v != 2) {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "Parameter semester harus bernilai 1 atau 2.")
			}
			semester = v
		}
		academicYear := strings.TrimSpace(c.Query("academicYear"))
		items, err := repo.GetTeacherWorkloads(c.UserContext(), academicYear, semester)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_WORKLOAD_ERROR", "Gagal memuat rekap beban JP guru.")
		}
		return response.OKWithMeta(c, items, fiber.Map{
			"total":        len(items),
			"academicYear": academicYear,
			"semester":     semester,
		})
	})
}
