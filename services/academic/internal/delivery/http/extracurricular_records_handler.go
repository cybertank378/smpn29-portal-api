package http

import (
	"context"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

var validExtraAttendanceStatuses = map[string]bool{
	"PRESENT":    true,
	"SICK":       true,
	"PERMISSION": true,
	"ABSENT":     true,
}

var validExtraPredicates = map[string]bool{
	"A": true,
	"B": true,
	"C": true,
	"D": true,
}

// ExtracurricularRecordsRepository mendefinisikan operasi DB presensi & nilai predikat ekskul.
type ExtracurricularRecordsRepository interface {
	ListExtracurricularAttendances(ctx context.Context, extraID, date string, year, month int) ([]acadpg.ExtracurricularAttendance, error)
	UpsertExtracurricularAttendancesBatch(ctx context.Context, extraID, sessionDate, recordedBy string, items []acadpg.ExtracurricularAttendance) (int, error)
	ListExtracurricularGrades(ctx context.Context, extraID, academicYear string, semester int) ([]acadpg.ExtracurricularGrade, error)
	UpsertExtracurricularGradesBatch(ctx context.Context, extraID, academicYear string, semester int, gradedBy string, items []acadpg.ExtracurricularGrade) (int, error)
}

// RegisterExtracurricularRecordsRoutes mendaftarkan endpoint presensi latihan & nilai predikat ekskul.
func RegisterExtracurricularRecordsRoutes(app *fiber.App, requireAuth fiber.Handler, repo ExtracurricularRecordsRepository) {
	sa := app.Group("/api/v1/student-affairs", requireAuth, sharedmw.RequirePermission("extracurriculars.manage"))

	sa.Get("/extracurriculars/:id/attendances", func(c *fiber.Ctx) error {
		date := strings.TrimSpace(c.Query("date"))
		if date != "" && !isValidISODate(date) {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Format date harus YYYY-MM-DD.")
		}
		year, month, ok := parseYearMonthFilter(c)
		if !ok {
			return nil
		}
		items, err := repo.ListExtracurricularAttendances(c.UserContext(), c.Params("id"), date, year, month)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "EXTRA_ATTENDANCE_LIST_ERROR", "Gagal memuat presensi ekstrakurikuler.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	sa.Post("/extracurriculars/:id/attendances/batch", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			SessionDate string                             `json:"sessionDate"`
			Items       []acadpg.ExtracurricularAttendance `json:"items"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format presensi ekstrakurikuler tidak valid.")
		}
		body.SessionDate = strings.TrimSpace(body.SessionDate)
		if !isValidISODate(body.SessionDate) || len(body.Items) == 0 || len(body.Items) > 200 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "sessionDate (YYYY-MM-DD) dan 1–200 items wajib diisi.")
		}
		for i := range body.Items {
			body.Items[i].StudentProfileID = strings.TrimSpace(body.Items[i].StudentProfileID)
			body.Items[i].Status = strings.ToUpper(strings.TrimSpace(body.Items[i].Status))
			if body.Items[i].StudentProfileID == "" || !validExtraAttendanceStatuses[body.Items[i].Status] {
				return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Setiap item wajib memiliki studentProfileId dan status (PRESENT/SICK/PERMISSION/ABSENT).")
			}
		}
		saved, err := repo.UpsertExtracurricularAttendancesBatch(c.UserContext(), c.Params("id"), body.SessionDate, p.ID, body.Items)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "EXTRA_ATTENDANCE_SAVE_ERROR", "Gagal menyimpan presensi batch ekstrakurikuler.")
		}
		return response.OK(c, fiber.Map{"extracurricularId": c.Params("id"), "sessionDate": body.SessionDate, "saved": saved})
	})

	sa.Get("/extracurriculars/:id/grades", func(c *fiber.Ctx) error {
		semester := 0
		if raw := strings.TrimSpace(c.Query("semester")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || (v != 1 && v != 2) {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "Parameter semester harus 1 atau 2.")
			}
			semester = v
		}
		items, err := repo.ListExtracurricularGrades(c.UserContext(), c.Params("id"), strings.TrimSpace(c.Query("academicYear")), semester)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "EXTRA_GRADE_LIST_ERROR", "Gagal memuat nilai predikat ekstrakurikuler.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	sa.Post("/extracurriculars/:id/grades/batch", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			AcademicYear string                        `json:"academicYear"`
			Semester     int                           `json:"semester"`
			Items        []acadpg.ExtracurricularGrade `json:"items"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format nilai ekstrakurikuler tidak valid.")
		}
		body.AcademicYear = strings.TrimSpace(body.AcademicYear)
		if body.AcademicYear == "" || (body.Semester != 1 && body.Semester != 2) || len(body.Items) == 0 || len(body.Items) > 200 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "academicYear, semester (1/2), dan 1–200 items wajib diisi.")
		}
		for i := range body.Items {
			body.Items[i].StudentProfileID = strings.TrimSpace(body.Items[i].StudentProfileID)
			body.Items[i].Predicate = strings.ToUpper(strings.TrimSpace(body.Items[i].Predicate))
			body.Items[i].Description = strings.TrimSpace(body.Items[i].Description)
			if body.Items[i].StudentProfileID == "" || !validExtraPredicates[body.Items[i].Predicate] || body.Items[i].Description == "" {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_PREDICATE", "Setiap item wajib memiliki studentProfileId, predicate (A/B/C/D), dan description.")
			}
		}
		saved, err := repo.UpsertExtracurricularGradesBatch(c.UserContext(), c.Params("id"), body.AcademicYear, body.Semester, p.ID, body.Items)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "EXTRA_GRADE_SAVE_ERROR", "Gagal menyimpan nilai predikat ekstrakurikuler.")
		}
		return response.OK(c, fiber.Map{"extracurricularId": c.Params("id"), "academicYear": body.AcademicYear, "semester": body.Semester, "saved": saved})
	})
}
