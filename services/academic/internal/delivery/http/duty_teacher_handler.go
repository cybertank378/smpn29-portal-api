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
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

// DutyTeacherRepository mendefinisikan operasi DB penjadwalan & operasional Guru Piket.
type DutyTeacherRepository interface {
	IsTeacherOnDutyToday(ctx context.Context, teacherID string, dayOfWeek int) (bool, error)
	ListDutySchedules(ctx context.Context, academicYear string, semester, dayOfWeek int) ([]acadpg.DutyTeacherSchedule, error)
	CreateDutySchedule(ctx context.Context, in acadpg.DutyTeacherSchedule) (acadpg.DutyTeacherSchedule, error)
	DeleteDutySchedule(ctx context.Context, id string) error
	GetDutyTeacherToday(ctx context.Context, date string, dayOfWeek int) (acadpg.DutyTeacherTodaySummary, error)
	ListTeacherAbsences(ctx context.Context, date string) ([]acadpg.TeacherAbsence, error)
	CreateTeacherAbsence(ctx context.Context, recordedBy string, in acadpg.TeacherAbsence) (acadpg.TeacherAbsence, error)
	UpdateTeacherAbsence(ctx context.Context, id, reason, substituteTeacherID string, taskNotes *string) error
	ListStudentGatePasses(ctx context.Context, date, passType string) ([]acadpg.StudentGatePass, error)
	CreateStudentGatePass(ctx context.Context, recordedBy string, in acadpg.StudentGatePass) (acadpg.StudentGatePass, error)
	ListDutyLogs(ctx context.Context, date, category string) ([]acadpg.DutyLog, error)
	CreateDutyLog(ctx context.Context, recordedBy string, in acadpg.DutyLog) (acadpg.DutyLog, error)
	DeleteDutyLog(ctx context.Context, id string) error
}

func requireDutyTeacherAccess(repo DutyTeacherRepository) fiber.Handler {
	return func(c *fiber.Ctx) error {
		p, ok := sharedmw.CurrentPrincipal(c)
		if !ok {
			return response.Error(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.")
		}
		if p.HasPermission("curriculum.manage") || p.HasPermission("students.manage") || p.HasPermission("executive.view") || p.HasPermission("*") {
			return c.Next()
		}
		onDuty, err := repo.IsTeacherOnDutyToday(c.UserContext(), p.ID, isoWeekday(time.Now()))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "DUTY_CHECK_ERROR", "Gagal memeriksa jadwal Guru Piket hari ini.")
		}
		if !onDuty {
			return response.Error(c, fiber.StatusForbidden, "FORBIDDEN_NOT_ON_DUTY", "Anda tidak terjadwal sebagai Guru Piket hari ini.")
		}
		return c.Next()
	}
}

// RegisterDutyTeacherRoutes mendaftarkan endpoint penjadwalan Wakasek Kurikulum dan operasional Guru Piket.
func RegisterDutyTeacherRoutes(app *fiber.App, requireAuth fiber.Handler, repo DutyTeacherRepository) {
	api := app.Group("/api/v1", requireAuth)

	// --- Penjadwalan Guru Piket oleh Wakasek Kurikulum ---
	curr := api.Group("/curriculum", sharedmw.RequirePermission("schedules.manage"))
	curr.Get("/duty-schedules", func(c *fiber.Ctx) error {
		semester, _ := strconv.Atoi(strings.TrimSpace(c.Query("semester")))
		dayOfWeek, _ := strconv.Atoi(strings.TrimSpace(c.Query("dayOfWeek")))
		items, err := repo.ListDutySchedules(c.UserContext(), strings.TrimSpace(c.Query("academicYear")), semester, dayOfWeek)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "DUTY_SCHEDULE_LIST_ERROR", "Gagal memuat jadwal Guru Piket.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})
	curr.Post("/duty-schedules", func(c *fiber.Ctx) error {
		var in acadpg.DutyTeacherSchedule
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format jadwal Guru Piket tidak valid.")
		}
		in.AcademicYear = strings.TrimSpace(in.AcademicYear)
		in.TeacherID = strings.TrimSpace(in.TeacherID)
		if in.AcademicYear == "" || in.TeacherID == "" || (in.Semester != 1 && in.Semester != 2) || in.DayOfWeek < 1 || in.DayOfWeek > 6 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "academicYear, semester (1/2), dayOfWeek (1-6), dan teacherId wajib diisi.")
		}
		created, err := repo.CreateDutySchedule(c.UserContext(), in)
		if err != nil {
			if errors.Is(err, acadpg.ErrDutyScheduleDuplicate) {
				return response.Error(c, fiber.StatusConflict, "DUTY_SCHEDULE_DUPLICATE", "Guru sudah terjadwal piket pada hari tersebut.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "DUTY_SCHEDULE_CREATE_ERROR", "Gagal menyimpan jadwal Guru Piket.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})
	curr.Delete("/duty-schedules/:id", func(c *fiber.Ctx) error {
		if err := repo.DeleteDutySchedule(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, acadpg.ErrDutyRecordNotFound) {
				return response.Error(c, fiber.StatusNotFound, "DUTY_SCHEDULE_NOT_FOUND", "Jadwal Guru Piket tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "DUTY_SCHEDULE_DELETE_ERROR", "Gagal menghapus jadwal Guru Piket.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	// --- Operasional Guru Piket ---
	duty := api.Group("/duty-teacher", requireDutyTeacherAccess(repo))
	duty.Get("/today", func(c *fiber.Ctx) error {
		now := time.Now()
		summary, err := repo.GetDutyTeacherToday(c.UserContext(), now.Format("2006-01-02"), isoWeekday(now))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "DUTY_TODAY_ERROR", "Gagal memuat ringkasan piket hari ini.")
		}
		return response.OK(c, summary)
	})

	duty.Get("/teacher-absences", func(c *fiber.Ctx) error {
		items, err := repo.ListTeacherAbsences(c.UserContext(), strings.TrimSpace(c.Query("date")))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_ABSENCE_LIST_ERROR", "Gagal memuat daftar guru tidak hadir.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})
	duty.Post("/teacher-absences", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var in acadpg.TeacherAbsence
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data guru tidak hadir tidak valid.")
		}
		in.AbsenceDate = strings.TrimSpace(in.AbsenceDate)
		if in.AbsenceDate == "" {
			in.AbsenceDate = time.Now().Format("2006-01-02")
		}
		in.TeacherID = strings.TrimSpace(in.TeacherID)
		in.Reason = strings.ToUpper(strings.TrimSpace(in.Reason))
		if in.TeacherID == "" || !isValidISODate(in.AbsenceDate) {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "teacherId dan absenceDate (YYYY-MM-DD) wajib valid.")
		}
		switch in.Reason {
		case "SICK", "PERMISSION", "DUTY", "UNKNOWN":
		default:
			return response.Error(c, fiber.StatusBadRequest, "INVALID_REASON", "reason harus SICK, PERMISSION, DUTY, atau UNKNOWN.")
		}
		created, err := repo.CreateTeacherAbsence(c.UserContext(), p.ID, in)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_ABSENCE_CREATE_ERROR", "Gagal menyimpan catatan guru tidak hadir.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})
	duty.Patch("/teacher-absences/:id", func(c *fiber.Ctx) error {
		var body struct {
			Reason              string  `json:"reason"`
			SubstituteTeacherID string  `json:"substituteTeacherId"`
			TaskNotes           *string `json:"taskNotes"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format pembaruan guru tidak hadir tidak valid.")
		}
		if err := repo.UpdateTeacherAbsence(c.UserContext(), c.Params("id"), body.Reason, body.SubstituteTeacherID, body.TaskNotes); err != nil {
			if errors.Is(err, acadpg.ErrDutyRecordNotFound) {
				return response.Error(c, fiber.StatusNotFound, "TEACHER_ABSENCE_NOT_FOUND", "Catatan guru tidak hadir tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_ABSENCE_UPDATE_ERROR", "Gagal memperbarui catatan guru tidak hadir.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	duty.Get("/gate-passes", func(c *fiber.Ctx) error {
		items, err := repo.ListStudentGatePasses(c.UserContext(), strings.TrimSpace(c.Query("date")), strings.TrimSpace(c.Query("passType")))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "GATE_PASS_LIST_ERROR", "Gagal memuat daftar izin gerbang siswa.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})
	duty.Post("/gate-passes", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var in acadpg.StudentGatePass
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data izin gerbang tidak valid.")
		}
		in.PassDate = strings.TrimSpace(in.PassDate)
		if in.PassDate == "" {
			in.PassDate = time.Now().Format("2006-01-02")
		}
		in.StudentProfileID = strings.TrimSpace(in.StudentProfileID)
		in.PassType = strings.ToUpper(strings.TrimSpace(in.PassType))
		in.PassTime = strings.TrimSpace(in.PassTime)
		in.Reason = strings.TrimSpace(in.Reason)
		if in.StudentProfileID == "" || !isValidISODate(in.PassDate) || in.PassTime == "" || in.Reason == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "studentProfileId, passDate, passTime, dan reason wajib diisi.")
		}
		if in.PassType != "LATE_ENTRY" && in.PassType != "EARLY_LEAVE" {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_PASS_TYPE", "passType harus LATE_ENTRY atau EARLY_LEAVE.")
		}
		created, err := repo.CreateStudentGatePass(c.UserContext(), p.ID, in)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "GATE_PASS_CREATE_ERROR", "Gagal menyimpan izin gerbang siswa.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	duty.Get("/logs", func(c *fiber.Ctx) error {
		items, err := repo.ListDutyLogs(c.UserContext(), strings.TrimSpace(c.Query("date")), strings.TrimSpace(c.Query("category")))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "DUTY_LOG_LIST_ERROR", "Gagal memuat jurnal piket.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})
	duty.Post("/logs", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var in acadpg.DutyLog
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format jurnal piket tidak valid.")
		}
		in.LogDate = strings.TrimSpace(in.LogDate)
		if in.LogDate == "" {
			in.LogDate = time.Now().Format("2006-01-02")
		}
		in.Category = strings.ToUpper(strings.TrimSpace(in.Category))
		in.Description = strings.TrimSpace(in.Description)
		if !isValidISODate(in.LogDate) || in.Description == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "logDate (YYYY-MM-DD) dan description wajib diisi.")
		}
		switch in.Category {
		case "INCIDENT", "VISITOR", "FACILITY", "GENERAL":
		default:
			return response.Error(c, fiber.StatusBadRequest, "INVALID_CATEGORY", "category harus INCIDENT, VISITOR, FACILITY, atau GENERAL.")
		}
		created, err := repo.CreateDutyLog(c.UserContext(), p.ID, in)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "DUTY_LOG_CREATE_ERROR", "Gagal menyimpan jurnal piket.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})
	duty.Delete("/logs/:id", func(c *fiber.Ctx) error {
		if err := repo.DeleteDutyLog(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, acadpg.ErrDutyRecordNotFound) {
				return response.Error(c, fiber.StatusNotFound, "DUTY_LOG_NOT_FOUND", "Entri jurnal piket tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "DUTY_LOG_DELETE_ERROR", "Gagal menghapus jurnal piket.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})
}
