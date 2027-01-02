package http

import (
	"context"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

// MasterDataRepository mendefinisikan kontrak persistence untuk Master Data Akademik.
type MasterDataRepository interface {
	ListAcademicYears(ctx context.Context) ([]acadpg.AcademicYearRecord, error)
	CreateAcademicYear(ctx context.Context, input acadpg.AcademicYearRecord) (acadpg.AcademicYearRecord, error)
	ActivateAcademicYear(ctx context.Context, id string, semester int) (acadpg.AcademicYearRecord, error)

	ListClasses(ctx context.Context, academicYear string) ([]acadpg.ClassRecord, error)
	CreateClass(ctx context.Context, input acadpg.ClassRecord) (acadpg.ClassRecord, error)
	UpdateClass(ctx context.Context, id string, input acadpg.ClassRecord) (acadpg.ClassRecord, error)
	DeleteClass(ctx context.Context, id string) error

	ListSubjects(ctx context.Context, activeOnly bool) ([]acadpg.SubjectRecord, error)
	CreateSubject(ctx context.Context, input acadpg.SubjectRecord) (acadpg.SubjectRecord, error)
	UpdateSubject(ctx context.Context, id string, input acadpg.SubjectRecord) (acadpg.SubjectRecord, error)
	DeleteSubject(ctx context.Context, id string) error

	PromoteOrGraduateClass(ctx context.Context, input acadpg.PromoteClassesInput) (int64, error)
}

// RegisterMasterDataRoutes mendaftarkan seluruh endpoint Master Data Akademik & Siklus Tahun Ajaran.
func RegisterMasterDataRoutes(app *fiber.App, requireAuth fiber.Handler, repo MasterDataRepository) {
	curr := app.Group("/api/v1/curriculum", requireAuth)
	manage := sharedmw.RequirePermission("curriculum.manage")

	// Academic Years
	curr.Get("/academic-years", func(c *fiber.Ctx) error {
		items, err := repo.ListAcademicYears(c.UserContext())
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "ACADEMIC_YEAR_LIST_ERROR", "Gagal memuat daftar tahun ajaran.")
		}
		return response.OK(c, items)
	})
	curr.Post("/academic-years", manage, func(c *fiber.Ctx) error {
		var body acadpg.AcademicYearRecord
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data tahun ajaran tidak valid.")
		}
		if strings.TrimSpace(body.Name) == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Nama tahun ajaran wajib diisi (contoh: 2026/2027).")
		}
		if body.ActiveSemester == 0 {
			body.ActiveSemester = 1
		}
		if body.ActiveSemester != 1 && body.ActiveSemester != 2 {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "activeSemester harus bernilai 1 atau 2.")
		}
		created, err := repo.CreateAcademicYear(c.UserContext(), body)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "ACADEMIC_YEAR_CREATE_ERROR", "Gagal membuat tahun ajaran baru.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})
	curr.Patch("/academic-years/:id/activate", manage, func(c *fiber.Ctx) error {
		var body struct {
			ActiveSemester int `json:"activeSemester"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format aktivasi tahun ajaran tidak valid.")
		}
		if body.ActiveSemester == 0 {
			body.ActiveSemester = 1
		}
		if body.ActiveSemester != 1 && body.ActiveSemester != 2 {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "activeSemester harus bernilai 1 atau 2.")
		}
		updated, err := repo.ActivateAcademicYear(c.UserContext(), c.Params("id"), body.ActiveSemester)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "ACADEMIC_YEAR_NOT_FOUND", "Tahun ajaran tidak ditemukan atau gagal diaktifkan.")
		}
		return response.OK(c, updated)
	})

	// Classes (didaftarkan /promote sebelum /:id agar tidak tertangkap sebagai parameter :id)
	curr.Post("/classes/promote", manage, func(c *fiber.Ctx) error {
		var body acadpg.PromoteClassesInput
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format permintaan kenaikan kelas tidak valid.")
		}
		body.SourceClassID = strings.TrimSpace(body.SourceClassID)
		body.TargetClassID = strings.TrimSpace(body.TargetClassID)
		if body.SourceClassID == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "sourceClassId wajib diisi.")
		}
		if !body.Graduate && body.TargetClassID == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "targetClassId wajib diisi jika graduate bernilai false.")
		}
		if !body.Graduate && body.SourceClassID == body.TargetClassID {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_TARGET_CLASS", "targetClassId tidak boleh sama dengan sourceClassId.")
		}
		affected, err := repo.PromoteOrGraduateClass(c.UserContext(), body)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "PROMOTE_ERROR", "Gagal memproses kenaikan kelas/kelulusan siswa.")
		}
		return response.OK(c, fiber.Map{
			"sourceClassId": body.SourceClassID,
			"targetClassId": body.TargetClassID,
			"graduate":      body.Graduate,
			"affected":      affected,
		})
	})

	curr.Get("/classes", func(c *fiber.Ctx) error {
		items, err := repo.ListClasses(c.UserContext(), c.Query("academicYear"))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CLASS_LIST_ERROR", "Gagal memuat daftar kelas.")
		}
		return response.OK(c, items)
	})
	curr.Post("/classes", manage, func(c *fiber.Ctx) error {
		var body acadpg.ClassRecord
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data kelas tidak valid.")
		}
		if strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.AcademicYear) == "" || body.GradeLevel < 7 || body.GradeLevel > 9 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "name, academicYear, dan gradeLevel (7–9) wajib valid.")
		}
		created, err := repo.CreateClass(c.UserContext(), body)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CLASS_CREATE_ERROR", "Gagal membuat kelas baru.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})
	curr.Patch("/classes/:id", manage, func(c *fiber.Ctx) error {
		var body acadpg.ClassRecord
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data kelas tidak valid.")
		}
		if strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.AcademicYear) == "" || body.GradeLevel < 7 || body.GradeLevel > 9 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "name, academicYear, dan gradeLevel (7–9) wajib valid.")
		}
		updated, err := repo.UpdateClass(c.UserContext(), c.Params("id"), body)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "CLASS_NOT_FOUND", "Kelas tidak ditemukan atau gagal diperbarui.")
		}
		return response.OK(c, updated)
	})
	curr.Delete("/classes/:id", manage, func(c *fiber.Ctx) error {
		if err := repo.DeleteClass(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, acadpg.ErrAcademicMasterInUse) {
				return response.Error(c, fiber.StatusConflict, "CLASS_IN_USE", "Kelas tidak dapat dihapus karena masih digunakan oleh data jadwal, presensi, atau nilai.")
			}
			return response.Error(c, fiber.StatusNotFound, "CLASS_NOT_FOUND", "Kelas tidak ditemukan.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	// Subjects
	curr.Get("/subjects", func(c *fiber.Ctx) error {
		activeOnly := strings.EqualFold(c.Query("activeOnly"), "true")
		items, err := repo.ListSubjects(c.UserContext(), activeOnly)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "SUBJECT_LIST_ERROR", "Gagal memuat daftar mata pelajaran.")
		}
		return response.OK(c, items)
	})
	curr.Post("/subjects", manage, func(c *fiber.Ctx) error {
		var body acadpg.SubjectRecord
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data mata pelajaran tidak valid.")
		}
		if strings.TrimSpace(body.Code) == "" || strings.TrimSpace(body.Name) == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "code dan name mata pelajaran wajib diisi.")
		}
		if !body.IsActive {
			body.IsActive = true
		}
		created, err := repo.CreateSubject(c.UserContext(), body)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "SUBJECT_CREATE_ERROR", "Gagal membuat mata pelajaran baru.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})
	curr.Patch("/subjects/:id", manage, func(c *fiber.Ctx) error {
		var body acadpg.SubjectRecord
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data mata pelajaran tidak valid.")
		}
		if strings.TrimSpace(body.Code) == "" || strings.TrimSpace(body.Name) == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "code dan name mata pelajaran wajib diisi.")
		}
		updated, err := repo.UpdateSubject(c.UserContext(), c.Params("id"), body)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "SUBJECT_NOT_FOUND", "Mata pelajaran tidak ditemukan atau gagal diperbarui.")
		}
		return response.OK(c, updated)
	})
	curr.Delete("/subjects/:id", manage, func(c *fiber.Ctx) error {
		if err := repo.DeleteSubject(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, acadpg.ErrAcademicMasterInUse) {
				return response.Error(c, fiber.StatusConflict, "SUBJECT_IN_USE", "Mata pelajaran tidak dapat dihapus karena masih digunakan oleh jadwal, perangkat ajar, atau nilai.")
			}
			return response.Error(c, fiber.StatusNotFound, "SUBJECT_NOT_FOUND", "Mata pelajaran tidak ditemukan.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})
}
