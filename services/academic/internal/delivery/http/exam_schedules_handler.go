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

var validExamScheduleTypes = map[string]bool{
	"PTS": true,
	"UTS": true,
	"PAS": true,
	"PAT": true,
	"UAS": true,
}

// ExamSchedulesRepository mendefinisikan operasi DB jadwal ujian & pengawas ruang.
type ExamSchedulesRepository interface {
	ListExamSchedules(ctx context.Context, academicYear string, semester int, examType string, gradeLevel int, examDate string) ([]acadpg.ExamSchedule, error)
	HasExamScheduleConflict(ctx context.Context, excludeID, examDate, startTime, endTime, roomName, proctorTeacherID string) (bool, error)
	CreateExamSchedule(ctx context.Context, in acadpg.ExamSchedule) (acadpg.ExamSchedule, error)
	UpdateExamSchedule(ctx context.Context, id string, in acadpg.ExamSchedule) error
	DeleteExamSchedule(ctx context.Context, id string) error
}

// RegisterExamSchedulesRoutes mendaftarkan endpoint manajemen ujian & pengawas ruang pada grup /api/v1/curriculum.
func RegisterExamSchedulesRoutes(app *fiber.App, requireAuth fiber.Handler, repo ExamSchedulesRepository) {
	curr := app.Group("/api/v1/curriculum", requireAuth)

	curr.Get("/exam-schedules", func(c *fiber.Ctx) error {
		semester, _ := strconv.Atoi(strings.TrimSpace(c.Query("semester")))
		gradeLevel, _ := strconv.Atoi(strings.TrimSpace(c.Query("gradeLevel")))
		examType := strings.ToUpper(strings.TrimSpace(c.Query("examType")))
		if examType != "" && !validExamScheduleTypes[examType] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_EXAM_TYPE", "Parameter examType harus PTS, UTS, PAS, PAT, atau UAS.")
		}
		items, err := repo.ListExamSchedules(
			c.UserContext(),
			strings.TrimSpace(c.Query("academicYear")),
			semester,
			examType,
			gradeLevel,
			strings.TrimSpace(c.Query("examDate")),
		)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "EXAM_SCHEDULE_LIST_ERROR", "Gagal memuat jadwal ujian.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	curr.Post("/exam-schedules", sharedmw.RequirePermission("schedules.manage"), func(c *fiber.Ctx) error {
		var in acadpg.ExamSchedule
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data jadwal ujian tidak valid.")
		}
		in.AcademicYear = strings.TrimSpace(in.AcademicYear)
		in.ExamType = strings.ToUpper(strings.TrimSpace(in.ExamType))
		in.SubjectID = strings.TrimSpace(in.SubjectID)
		in.ExamDate = strings.TrimSpace(in.ExamDate)
		in.StartTime = strings.TrimSpace(in.StartTime)
		in.EndTime = strings.TrimSpace(in.EndTime)

		if in.AcademicYear == "" || in.SubjectID == "" || !isValidISODate(in.ExamDate) || in.StartTime == "" || in.EndTime == "" || in.EndTime <= in.StartTime {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "academicYear, subjectId, examDate (YYYY-MM-DD), startTime, dan endTime > startTime wajib diisi.")
		}
		if in.Semester != 1 && in.Semester != 2 {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "semester harus bernilai 1 atau 2.")
		}
		if in.GradeLevel != 7 && in.GradeLevel != 8 && in.GradeLevel != 9 {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_GRADE_LEVEL", "gradeLevel harus bernilai 7, 8, atau 9.")
		}
		if !validExamScheduleTypes[in.ExamType] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_EXAM_TYPE", "examType harus PTS, UTS, PAS, PAT, atau UAS.")
		}

		room, proctor := "", ""
		if in.RoomName != nil {
			room = *in.RoomName
		}
		if in.ProctorTeacherID != nil {
			proctor = *in.ProctorTeacherID
		}
		conflict, err := repo.HasExamScheduleConflict(c.UserContext(), "", in.ExamDate, in.StartTime, in.EndTime, room, proctor)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "EXAM_CONFLICT_CHECK_ERROR", "Gagal memeriksa bentrok jadwal ujian.")
		}
		if conflict {
			return response.Error(c, fiber.StatusConflict, "EXAM_SCHEDULE_CONFLICT", "Ruang ujian atau guru pengawas sudah terjadwal pada tanggal dan jam yang sama.")
		}

		created, err := repo.CreateExamSchedule(c.UserContext(), in)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "EXAM_SCHEDULE_CREATE_ERROR", "Gagal menyimpan jadwal ujian.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	curr.Patch("/exam-schedules/:id", sharedmw.RequirePermission("schedules.manage"), func(c *fiber.Ctx) error {
		var in acadpg.ExamSchedule
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format pembaruan jadwal ujian tidak valid.")
		}
		in.ExamDate = strings.TrimSpace(in.ExamDate)
		in.StartTime = strings.TrimSpace(in.StartTime)
		in.EndTime = strings.TrimSpace(in.EndTime)
		if in.ExamDate != "" && !isValidISODate(in.ExamDate) {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Format examDate harus YYYY-MM-DD.")
		}
		if in.StartTime != "" && in.EndTime != "" && in.EndTime <= in.StartTime {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "endTime harus lebih besar dari startTime.")
		}

		room, proctor := "", ""
		if in.RoomName != nil {
			room = *in.RoomName
		}
		if in.ProctorTeacherID != nil {
			proctor = *in.ProctorTeacherID
		}
		if in.ExamDate != "" && in.StartTime != "" && in.EndTime != "" {
			conflict, err := repo.HasExamScheduleConflict(c.UserContext(), c.Params("id"), in.ExamDate, in.StartTime, in.EndTime, room, proctor)
			if err != nil {
				return response.Error(c, fiber.StatusInternalServerError, "EXAM_CONFLICT_CHECK_ERROR", "Gagal memeriksa bentrok jadwal ujian.")
			}
			if conflict {
				return response.Error(c, fiber.StatusConflict, "EXAM_SCHEDULE_CONFLICT", "Ruang ujian atau guru pengawas sudah terjadwal pada tanggal dan jam yang sama.")
			}
		}

		if err := repo.UpdateExamSchedule(c.UserContext(), c.Params("id"), in); err != nil {
			if errors.Is(err, acadpg.ErrExamScheduleNotFound) {
				return response.Error(c, fiber.StatusNotFound, "EXAM_SCHEDULE_NOT_FOUND", "Jadwal ujian tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "EXAM_SCHEDULE_UPDATE_ERROR", "Gagal memperbarui jadwal ujian.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	curr.Delete("/exam-schedules/:id", sharedmw.RequirePermission("schedules.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteExamSchedule(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, acadpg.ErrExamScheduleNotFound) {
				return response.Error(c, fiber.StatusNotFound, "EXAM_SCHEDULE_NOT_FOUND", "Jadwal ujian tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "EXAM_SCHEDULE_DELETE_ERROR", "Gagal menghapus jadwal ujian.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})
}
