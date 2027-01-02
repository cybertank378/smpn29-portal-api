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
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// StudentSelfRepository mendefinisikan query mandiri akun Siswa berbasis p.ID (anti-IDOR).
// TIDAK pernah memuat atau mengekspos tabel counseling_logs (catatan konseling privat BK).
type StudentSelfRepository interface {
	FindStudentProfileIDByUserID(ctx context.Context, userID string) (string, error)
	GetStudentProfileByUserID(ctx context.Context, userID string) (domain.StudentProfile, error)
	ListStudentSchedulesByUserID(ctx context.Context, userID string, dayOfWeek int, academicYear string, semester int) ([]domain.ScheduleItem, error)
	ListChildDisciplinePoints(ctx context.Context, studentProfileID string) ([]domain.DisciplinePoint, int64, int64, error)
	ListChildAchievements(ctx context.Context, studentProfileID string) ([]acadpg.StudentAchievement, error)
	ListChildExtracurriculars(ctx context.Context, studentProfileID string) ([]acadpg.ChildExtracurricular, error)
	ListAvailableExtracurriculars(ctx context.Context, studentProfileID, academicYear string) ([]acadpg.AvailableExtracurricular, error)
	RegisterStudentExtracurricular(ctx context.Context, studentProfileID, extracurricularID, academicYear string) (acadpg.ChildExtracurricular, error)
	UnregisterStudentExtracurricular(ctx context.Context, studentProfileID, extracurricularID, academicYear string) error
	ListStudentLeaveRequests(ctx context.Context, studentProfileID, status string) ([]domain.LeaveRequest, error)
}

// RegisterStudentSelfRoutes mendaftarkan endpoint profil, jadwal mingguan, karakter, kegiatan, dan izin siswa aktif.
func RegisterStudentSelfRoutes(app *fiber.App, requireAuth fiber.Handler, repo StudentSelfRepository) {
	student := app.Group("/api/v1/student", requireAuth)

	student.Get("/profile", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		profile, err := repo.GetStudentProfileByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan atau belum tertaut pada akun ini.")
		}
		return response.OK(c, profile)
	})

	student.Get("/schedules", func(c *fiber.Ctx) error {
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

		items, err := repo.ListStudentSchedulesByUserID(c.UserContext(), p.ID, dayOfWeek, academicYear, semester)
		if err != nil {
			if strings.Contains(err.Error(), "profil siswa tidak ditemukan") {
				return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan atau belum tertaut pada akun ini.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_SCHEDULES_ERROR", "Gagal memuat jadwal pelajaran siswa.")
		}
		return response.OKWithMeta(c, items, fiber.Map{
			"total":        len(items),
			"dayOfWeek":    dayOfWeek,
			"academicYear": academicYear,
			"semester":     semester,
		})
	})

	student.Get("/discipline-points", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID, err := repo.FindStudentProfileIDByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan atau belum tertaut pada akun ini.")
		}
		items, meritTotal, violationTotal, err := repo.ListChildDisciplinePoints(c.UserContext(), studentID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_DISCIPLINE_ERROR", "Gagal memuat riwayat poin kedisiplinan siswa.")
		}
		return response.OKWithMeta(c, items, fiber.Map{
			"meritTotal":     meritTotal,
			"violationTotal": violationTotal,
			"netPoints":      meritTotal - violationTotal,
		})
	})

	student.Get("/achievements", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID, err := repo.FindStudentProfileIDByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan atau belum tertaut pada akun ini.")
		}
		items, err := repo.ListChildAchievements(c.UserContext(), studentID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_ACHIEVEMENTS_ERROR", "Gagal memuat daftar prestasi siswa.")
		}
		return response.OK(c, items)
	})

	student.Get("/extracurriculars", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID, err := repo.FindStudentProfileIDByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan atau belum tertaut pada akun ini.")
		}
		items, err := repo.ListChildExtracurriculars(c.UserContext(), studentID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_EXTRACURRICULARS_ERROR", "Gagal memuat daftar ekstrakurikuler siswa.")
		}
		return response.OK(c, items)
	})

	student.Get("/extracurriculars/available", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID, err := repo.FindStudentProfileIDByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan atau belum tertaut pada akun ini.")
		}
		items, err := repo.ListAvailableExtracurriculars(c.UserContext(), studentID, strings.TrimSpace(c.Query("academicYear")))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_AVAILABLE_EXTRA_ERROR", "Gagal memuat daftar ekstrakurikuler tersedia.")
		}
		return response.OK(c, items)
	})

	student.Post("/extracurriculars/register", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID, err := repo.FindStudentProfileIDByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan atau belum tertaut pada akun ini.")
		}
		var body struct {
			ExtracurricularID string `json:"extracurricularId"`
			AcademicYear      string `json:"academicYear"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data pendaftaran ekstrakurikuler tidak valid.")
		}
		body.ExtracurricularID = strings.TrimSpace(body.ExtracurricularID)
		body.AcademicYear = strings.TrimSpace(body.AcademicYear)
		if body.ExtracurricularID == "" || body.AcademicYear == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "extracurricularId dan academicYear wajib diisi.")
		}

		item, err := repo.RegisterStudentExtracurricular(c.UserContext(), studentID, body.ExtracurricularID, body.AcademicYear)
		if err != nil {
			switch {
			case errors.Is(err, acadpg.ErrExtracurricularNotFound):
				return response.Error(c, fiber.StatusNotFound, "EXTRACURRICULAR_NOT_FOUND", "Ekstrakurikuler tidak ditemukan.")
			case errors.Is(err, acadpg.ErrExtracurricularInactive):
				return response.Error(c, fiber.StatusBadRequest, "EXTRACURRICULAR_INACTIVE", "Ekstrakurikuler ini sedang tidak aktif.")
			case errors.Is(err, acadpg.ErrExtracurricularAlreadyRegistered):
				return response.Error(c, fiber.StatusConflict, "ALREADY_REGISTERED", "Anda sudah terdaftar pada ekstrakurikuler ini untuk tahun ajaran tersebut.")
			case errors.Is(err, acadpg.ErrExtracurricularMaxReached):
				return response.Error(c, fiber.StatusBadRequest, "MAX_EXTRACURRICULAR_REACHED", "Batas maksimal 2 ekstrakurikuler aktif per tahun ajaran telah tercapai.")
			default:
				return response.Error(c, fiber.StatusInternalServerError, "EXTRACURRICULAR_REGISTER_ERROR", "Gagal mendaftar ekstrakurikuler.")
			}
		}
		return response.Success(c, fiber.StatusCreated, item, nil)
	})

	student.Delete("/extracurriculars/:id/unregister", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID, err := repo.FindStudentProfileIDByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan atau belum tertaut pada akun ini.")
		}
		extraID := strings.TrimSpace(c.Params("id"))
		if err := repo.UnregisterStudentExtracurricular(c.UserContext(), studentID, extraID, strings.TrimSpace(c.Query("academicYear"))); err != nil {
			if errors.Is(err, acadpg.ErrExtracurricularMembershipNotFound) {
				return response.Error(c, fiber.StatusNotFound, "EXTRACURRICULAR_NOT_REGISTERED", "Anda belum terdaftar pada ekstrakurikuler ini.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "EXTRACURRICULAR_UNREGISTER_ERROR", "Gagal membatalkan keanggotaan ekstrakurikuler.")
		}
		return response.OK(c, fiber.Map{"extracurricularId": extraID, "unregistered": true})
	})

	student.Get("/leave-requests", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID, err := repo.FindStudentProfileIDByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan atau belum tertaut pada akun ini.")
		}
		status := strings.ToUpper(strings.TrimSpace(c.Query("status")))
		if status != "" && status != "PENDING" && status != "APPROVED" && status != "REJECTED" {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "Parameter status harus PENDING, APPROVED, atau REJECTED.")
		}
		items, err := repo.ListStudentLeaveRequests(c.UserContext(), studentID, status)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_LEAVE_LIST_ERROR", "Gagal memuat riwayat pengajuan izin siswa.")
		}
		return response.OK(c, items)
	})
}
