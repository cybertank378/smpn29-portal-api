package http

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

var validEmploymentStatuses = map[string]bool{
	"PNS":     true,
	"PPPK":    true,
	"HONORER": true,
	"KONTRAK": true,
}

var validMutationTypes = map[string]bool{
	"IN":        true,
	"OUT":       true,
	"GRADUATED": true,
	"DROPOUT":   true,
}

// TUMutationsRepository mendefinisikan operasi input satuan SIS/GTK dan mutasi siswa.
type TUMutationsRepository interface {
	CreateStudent(ctx context.Context, in opspg.CreateStudentInput) (domain.StudentRecord, error)
	CreateStaff(ctx context.Context, in opspg.CreateStaffInput) (domain.StaffRecord, error)
	ListStudentMutations(ctx context.Context, mutationType string, year int, p domain.Pagination) ([]opspg.StudentMutation, int, error)
	CreateStudentMutation(ctx context.Context, recordedBy string, in opspg.StudentMutation) (opspg.StudentMutation, error)
}

// RegisterTUMutationsRoutes mendaftarkan endpoint tambah satuan SIS/GTK & mutasi siswa.
func RegisterTUMutationsRoutes(app *fiber.App, requireAuth fiber.Handler, repo TUMutationsRepository) {
	admin := app.Group("/api/v1/administration", requireAuth)

	admin.Post("/students", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		var in opspg.CreateStudentInput
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data siswa tidak valid.")
		}
		in.UserID = strings.TrimSpace(in.UserID)
		in.NIS = strings.TrimSpace(in.NIS)
		in.Gender = strings.ToUpper(strings.TrimSpace(in.Gender))
		if in.UserID == "" || in.NIS == "" || (in.Gender != "L" && in.Gender != "P") {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "userId, nis, dan gender (L/P) wajib diisi.")
		}
		rec, err := repo.CreateStudent(c.UserContext(), in)
		if err != nil {
			if errors.Is(err, opspg.ErrStudentDuplicate) {
				return response.Error(c, fiber.StatusConflict, "STUDENT_DUPLICATE", "Data siswa (userId/nis/nisn) sudah terdaftar.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_CREATE_ERROR", "Gagal menambahkan data siswa.")
		}
		return response.Success(c, fiber.StatusCreated, rec, nil)
	})

	admin.Post("/staff", sharedmw.RequirePermission("staff.manage"), func(c *fiber.Ctx) error {
		var in opspg.CreateStaffInput
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data GTK tidak valid.")
		}
		in.UserID = strings.TrimSpace(in.UserID)
		in.EmploymentStatus = strings.ToUpper(strings.TrimSpace(in.EmploymentStatus))
		if in.UserID == "" || !validEmploymentStatuses[in.EmploymentStatus] {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "userId dan employmentStatus (PNS/PPPK/HONORER/KONTRAK) wajib diisi.")
		}
		rec, err := repo.CreateStaff(c.UserContext(), in)
		if err != nil {
			if errors.Is(err, opspg.ErrStaffDuplicate) {
				return response.Error(c, fiber.StatusConflict, "STAFF_DUPLICATE", "Data GTK (userId/nip/nuptk) sudah terdaftar.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "STAFF_CREATE_ERROR", "Gagal menambahkan data GTK.")
		}
		return response.Success(c, fiber.StatusCreated, rec, nil)
	})

	admin.Get("/mutations", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		mutationType := strings.ToUpper(strings.TrimSpace(c.Query("mutationType")))
		if mutationType != "" && !validMutationTypes[mutationType] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_MUTATION_TYPE", "mutationType harus IN, OUT, GRADUATED, atau DROPOUT.")
		}
		year := 0
		if raw := strings.TrimSpace(c.Query("year")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 2000 || v > 2100 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_YEAR", "Parameter year tidak valid.")
			}
			year = v
		}
		p := parsePagination(c)
		items, total, err := repo.ListStudentMutations(c.UserContext(), mutationType, year, p)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "MUTATION_LIST_ERROR", "Gagal memuat riwayat mutasi siswa.")
		}
		p.Total = total
		return response.OKWithMeta(c, items, p)
	})

	admin.Post("/mutations", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		principal, _ := sharedmw.CurrentPrincipal(c)
		var in opspg.StudentMutation
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data mutasi siswa tidak valid.")
		}
		in.StudentProfileID = strings.TrimSpace(in.StudentProfileID)
		in.MutationType = strings.ToUpper(strings.TrimSpace(in.MutationType))
		in.MutationDate = strings.TrimSpace(in.MutationDate)
		if in.MutationDate == "" {
			in.MutationDate = time.Now().Format("2006-01-02")
		}
		if in.StudentProfileID == "" || !validMutationTypes[in.MutationType] {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "studentProfileId dan mutationType (IN/OUT/GRADUATED/DROPOUT) wajib valid.")
		}
		if len(in.MutationDate) != 10 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Format mutationDate harus YYYY-MM-DD.")
		}
		if _, err := time.Parse("2006-01-02", in.MutationDate); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Format mutationDate harus YYYY-MM-DD.")
		}

		created, err := repo.CreateStudentMutation(c.UserContext(), principal.ID, in)
		if err != nil {
			if errors.Is(err, opspg.ErrStudentProfileNotFound) {
				return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "MUTATION_CREATE_ERROR", "Gagal mencatat mutasi siswa.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})
}
