package http

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// PortalExtendedRepository mendefinisikan query lanjutan untuk Parent, Student, dan Homeroom.
type PortalExtendedRepository interface {
	IsParentOfStudent(ctx context.Context, parentUserID, studentProfileID string) (bool, error)
	GetChildProfile(ctx context.Context, studentProfileID string) (domain.ChildProfile, error)
	ListParentLeaveRequests(ctx context.Context, parentUserID, studentID, status string) ([]domain.LeaveRequest, error)
	ListChildReportCards(ctx context.Context, studentProfileID string) ([]domain.ReportCardItem, error)
	FindStudentProfileIDByUserID(ctx context.Context, userID string) (string, error)
	ListStudentAttendances(ctx context.Context, studentProfileID string, year, month int) ([]acadpg.AttendanceEntry, error)
	ListStudentExamGrades(ctx context.Context, studentProfileID, academicYear string, semester int, examType string) ([]acadpg.ExamGradeRow, error)
	GetHomeroomAttendanceSummary(ctx context.Context, classID, date string, year, month int) (domain.AttendanceSummary, error)
	ListHomeroomDisciplinePoints(ctx context.Context, classID string) ([]domain.DisciplinePoint, error)
	UpdateHomeroomReportCardNotes(ctx context.Context, reportCardID, classID, notes string) error
}

// RegisterPortalExtendedRoutes mendaftarkan endpoint tambahan Parent, Student, dan Homeroom.
func RegisterPortalExtendedRoutes(app *fiber.App, requireAuth fiber.Handler, repo PortalExtendedRepository) {
	api := app.Group("/api/v1", requireAuth)

	// --- Parent (verifikasi relasi via IsParentOfStudent) ---
	parent := api.Group("/parent")
	parent.Get("/leave-requests", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		status := strings.ToUpper(strings.TrimSpace(c.Query("status")))
		if status != "" && status != "PENDING" && status != "APPROVED" && status != "REJECTED" {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "Parameter status harus PENDING, APPROVED, atau REJECTED.")
		}
		items, err := repo.ListParentLeaveRequests(c.UserContext(), p.ID, strings.TrimSpace(c.Query("studentId")), status)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "PARENT_LEAVE_LIST_ERROR", "Gagal memuat riwayat pengajuan izin.")
		}
		return response.OK(c, items)
	})
	parent.Get("/children/:studentId/profile", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID := c.Params("studentId")
		if !verifyChildAccess(c, repo, p.ID, studentID) {
			return nil
		}
		profile, err := repo.GetChildProfile(c.UserContext(), studentID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "CHILD_PROFILE_NOT_FOUND", "Profil anak tidak ditemukan.")
		}
		return response.OK(c, profile)
	})
	parent.Get("/children/:studentId/report-cards", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID := c.Params("studentId")
		if !verifyChildAccess(c, repo, p.ID, studentID) {
			return nil
		}
		items, err := repo.ListChildReportCards(c.UserContext(), studentID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CHILD_REPORT_ERROR", "Gagal memuat daftar e-Rapor anak.")
		}
		return response.OK(c, items)
	})
	parent.Get("/children/:studentId/attendances", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID := c.Params("studentId")
		if !verifyChildAccess(c, repo, p.ID, studentID) {
			return nil
		}
		year, month, ok := parseYearMonthFilter(c)
		if !ok {
			return nil
		}
		now := time.Now()
		if year == 0 {
			year = now.Year()
		}
		if month == 0 {
			month = int(now.Month())
		}
		items, err := repo.ListStudentAttendances(c.UserContext(), studentID, year, month)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CHILD_ATTENDANCE_ERROR", "Gagal memuat riwayat presensi anak.")
		}
		return response.OKWithMeta(c, items, fiber.Map{
			"year":    year,
			"month":   month,
			"summary": summarizeAttendances(items),
		})
	})
	parent.Get("/children/:studentId/grades", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID := c.Params("studentId")
		if !verifyChildAccess(c, repo, p.ID, studentID) {
			return nil
		}
		academicYear, semester, examType, ok := parseGradeFilter(c)
		if !ok {
			return nil
		}
		items, err := repo.ListStudentExamGrades(c.UserContext(), studentID, academicYear, semester, examType)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CHILD_GRADES_ERROR", "Gagal memuat nilai ujian anak.")
		}
		return response.OK(c, items)
	})

	// --- Student (scoped ke p.ID siswa aktif) ---
	student := api.Group("/student")
	student.Get("/attendances", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID, err := repo.FindStudentProfileIDByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan.")
		}
		year, month, ok := parseYearMonthFilter(c)
		if !ok {
			return nil
		}
		now := time.Now()
		if year == 0 {
			year = now.Year()
		}
		if month == 0 {
			month = int(now.Month())
		}
		items, err := repo.ListStudentAttendances(c.UserContext(), studentID, year, month)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_ATTENDANCE_ERROR", "Gagal memuat riwayat presensi pribadi.")
		}
		return response.OKWithMeta(c, items, fiber.Map{
			"year":    year,
			"month":   month,
			"summary": summarizeAttendances(items),
		})
	})
	student.Get("/grades", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		studentID, err := repo.FindStudentProfileIDByUserID(c.UserContext(), p.ID)
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "STUDENT_PROFILE_NOT_FOUND", "Profil siswa tidak ditemukan.")
		}
		academicYear, semester, examType, ok := parseGradeFilter(c)
		if !ok {
			return nil
		}
		items, err := repo.ListStudentExamGrades(c.UserContext(), studentID, academicYear, semester, examType)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "STUDENT_GRADES_ERROR", "Gagal memuat rincian nilai ujian pribadi.")
		}
		return response.OK(c, items)
	})

	// --- Homeroom / Wali Kelas (wajib resolveHomeroomScope) ---
	h := &Handler{}
	homeroom := api.Group("/homeroom")
	homeroom.Get("/attendances/summary", func(c *fiber.Ctx) error {
		classID, allowed := h.resolveHomeroomScope(c)
		if !allowed {
			return response.Error(c, fiber.StatusForbidden, "FORBIDDEN_CLASS_SCOPE", "Akses rekap presensi dibatasi pada rombel Wali Kelas Anda.")
		}
		date := strings.TrimSpace(c.Query("date"))
		year, month, ok := parseYearMonthFilter(c)
		if !ok {
			return nil
		}
		summary, err := repo.GetHomeroomAttendanceSummary(c.UserContext(), classID, date, year, month)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "HOMEROOM_SUMMARY_ERROR", "Gagal memuat rekap presensi rombel.")
		}
		return response.OK(c, summary)
	})
	homeroom.Get("/discipline-points", func(c *fiber.Ctx) error {
		classID, allowed := h.resolveHomeroomScope(c)
		if !allowed {
			return response.Error(c, fiber.StatusForbidden, "FORBIDDEN_CLASS_SCOPE", "Akses poin kedisiplinan dibatasi pada rombel Wali Kelas Anda.")
		}
		items, err := repo.ListHomeroomDisciplinePoints(c.UserContext(), classID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "HOMEROOM_DISCIPLINE_ERROR", "Gagal memuat poin kedisiplinan rombel.")
		}
		return response.OK(c, items)
	})
	homeroom.Patch("/report-cards/:id/notes", func(c *fiber.Ctx) error {
		classID, allowed := h.resolveHomeroomScope(c)
		if !allowed {
			return response.Error(c, fiber.StatusForbidden, "FORBIDDEN_CLASS_SCOPE", "Anda hanya berwenang mengisi catatan e-Rapor siswa pada rombel Anda.")
		}
		var body struct {
			Notes string `json:"notes"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format catatan wali kelas tidak valid.")
		}
		if err := repo.UpdateHomeroomReportCardNotes(c.UserContext(), c.Params("id"), classID, body.Notes); err != nil {
			return response.Error(c, fiber.StatusNotFound, "REPORT_CARD_NOT_FOUND", "e-Rapor tidak ditemukan pada rombel Anda.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})
}

func verifyChildAccess(c *fiber.Ctx, repo PortalExtendedRepository, parentUserID, studentID string) bool {
	linked, err := repo.IsParentOfStudent(c.UserContext(), parentUserID, studentID)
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

func parseYearMonthFilter(c *fiber.Ctx) (int, int, bool) {
	year, month := 0, 0
	if raw := strings.TrimSpace(c.Query("year")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 2000 || v > 2100 {
			_ = response.Error(c, fiber.StatusBadRequest, "INVALID_YEAR", "Parameter year tidak valid.")
			return 0, 0, false
		}
		year = v
	}
	if raw := strings.TrimSpace(c.Query("month")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 12 {
			_ = response.Error(c, fiber.StatusBadRequest, "INVALID_MONTH", "Parameter month harus bernilai 1–12.")
			return 0, 0, false
		}
		month = v
	}
	return year, month, true
}

func parseGradeFilter(c *fiber.Ctx) (string, int, string, bool) {
	academicYear := strings.TrimSpace(c.Query("academicYear"))
	semester := 0
	if raw := strings.TrimSpace(c.Query("semester")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || (v != 1 && v != 2) {
			_ = response.Error(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "Parameter semester harus bernilai 1 atau 2.")
			return "", 0, "", false
		}
		semester = v
	}
	examType := strings.ToUpper(strings.TrimSpace(c.Query("examType")))
	if examType != "" && !validExamTypes[examType] {
		_ = response.Error(c, fiber.StatusBadRequest, "INVALID_EXAM_TYPE", "Parameter examType harus PTS, UTS, PAS, PAT, UAS, atau TUGAS.")
		return "", 0, "", false
	}
	return academicYear, semester, examType, true
}

func summarizeAttendances(items []acadpg.AttendanceEntry) domain.AttendanceSummary {
	var summary domain.AttendanceSummary
	for _, it := range items {
		switch strings.ToUpper(it.Status) {
		case "PRESENT":
			summary.Present++
		case "LATE":
			summary.Late++
		case "SICK":
			summary.Sick++
		case "PERMISSION":
			summary.Permission++
		case "ABSENT":
			summary.Absent++
		}
	}
	return summary
}
