package http

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/moodle"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

// Handler menangani seluruh endpoint HTTP untuk microservice academic-service.
type Handler struct {
	repo   domain.AcademicRepository
	moodle *moodle.Client
}

// NewHandler membuat instance Handler baru.
func NewHandler(repo domain.AcademicRepository, moodleClient *moodle.Client) *Handler {
	return &Handler{repo: repo, moodle: moodleClient}
}

// RegisterRoutes mendaftarkan seluruh route executive, curriculum, student-affairs, counseling, moodle-bridge, dan health.
func (h *Handler) RegisterRoutes(app *fiber.App, requireAuth fiber.Handler, healthFn fiber.Handler) {
	app.Get("/health", healthFn)

	api := app.Group("/api/v1", requireAuth)

	// Executive (Kepsek / Pimpinan)
	exec := api.Group("/executive", sharedmw.RequirePermission("executive.view"))
	exec.Get("/kpi", h.GetExecutiveKPI)
	exec.Get("/approvals", h.ListApprovals)
	exec.Patch("/approvals/:id", sharedmw.RequirePermission("approvals.manage"), h.DecideApproval)
	exec.Get("/ews", h.ListEWSAlerts)

	// Curriculum (Kurikulum, Jadwal Anti-Bentrok, CBT, e-Rapor)
	curr := api.Group("/curriculum")
	curr.Get("/schedules", h.ListSchedules)
	curr.Post("/schedules", sharedmw.RequirePermission("schedules.manage"), h.CreateSchedule)
	curr.Get("/teaching-documents", h.ListTeachingDocuments)
	curr.Get("/report-cards/progress", h.GetReportCardProgress)

	// Student Affairs (Presensi, Izin, Poin, Ekskul)
	sa := api.Group("/student-affairs")
	sa.Post("/attendances", sharedmw.RequirePermission("attendance.write"), h.UpsertAttendance)
	sa.Get("/leave-requests", h.ListLeaveRequests)
	sa.Get("/discipline-points", h.ListDisciplinePoints)
	sa.Get("/extracurriculars", h.ListExtracurriculars)

	// Counseling (Isolasi RBAC ketat: hanya COUNSELOR atau izin eksplisit counseling.*)
	counsel := api.Group("/counseling", requireCounselingAccess())
	counsel.Get("/logs", h.ListCounselingLogs)
	counsel.Post("/logs", h.CreateCounselingLog)

	// Moodle Bridge (WAJIB Redis cache SWR)
	mb := api.Group("/moodle-bridge")
	mb.Get("/courses", h.GetMoodleCourses)
	mb.Get("/assignments", h.GetMoodleAssignments)
	mb.Get("/summary", h.GetMoodleSummary)

	h.registerExtendedRoutes(api)
}

func requireCounselingAccess() fiber.Handler {
	return func(c *fiber.Ctx) error {
		p, ok := sharedmw.CurrentPrincipal(c)
		if !ok {
			return writeError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan untuk mengakses layanan BK.")
		}
		if !domain.CanAccessCounseling(p.Roles, p.Permissions) {
			return writeError(c, fiber.StatusForbidden, "FORBIDDEN_COUNSELING", "Akses data BK dibatasi khusus untuk Guru BK atau pemilik izin khusus.")
		}
		return c.Next()
	}
}

func (h *Handler) GetExecutiveKPI(c *fiber.Ctx) error {
	kpi, err := h.repo.GetExecutiveKPI(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "EXECUTIVE_KPI_ERROR", "Gagal memuat KPI eksekutif.")
	}
	return writeOK(c, kpi)
}

func (h *Handler) ListApprovals(c *fiber.Ctx) error {
	items, err := h.repo.ListApprovals(c.UserContext(), strings.ToUpper(strings.TrimSpace(c.Query("status"))))
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "APPROVAL_LIST_ERROR", "Gagal memuat daftar persetujuan.")
	}
	return writeOK(c, items)
}

func (h *Handler) DecideApproval(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var body struct {
		Status string `json:"status"`
		Notes  string `json:"notes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data keputusan tidak valid.")
	}
	status := strings.ToUpper(strings.TrimSpace(body.Status))
	if status != "APPROVED" && status != "REJECTED" {
		return writeError(c, fiber.StatusBadRequest, "INVALID_STATUS", "Status keputusan harus APPROVED atau REJECTED.")
	}
	if err := h.repo.DecideApproval(c.UserContext(), c.Params("id"), p.ID, status, strings.TrimSpace(body.Notes)); err != nil {
		return writeError(c, fiber.StatusInternalServerError, "APPROVAL_DECIDE_ERROR", "Gagal menyimpan keputusan persetujuan.")
	}
	return writeOK(c, fiber.Map{"id": c.Params("id"), "status": status})
}

func (h *Handler) ListEWSAlerts(c *fiber.Ctx) error {
	alerts, err := h.repo.ListEWSAlerts(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "EWS_ERROR", "Gagal memuat peringatan dini (EWS).")
	}
	return writeOK(c, alerts)
}

func (h *Handler) ListSchedules(c *fiber.Ctx) error {
	items, err := h.repo.ListSchedules(c.UserContext(), strings.TrimSpace(c.Query("classId")), strings.TrimSpace(c.Query("teacherId")))
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "SCHEDULE_LIST_ERROR", "Gagal memuat jadwal pelajaran.")
	}
	return writeOK(c, items)
}

func (h *Handler) CreateSchedule(c *fiber.Ctx) error {
	var item domain.ScheduleItem
	if err := c.BodyParser(&item); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data jadwal tidak valid.")
	}
	if item.AcademicYear == "" || item.ClassID == "" || item.SubjectID == "" || item.TeacherID == "" || item.StartTime == "" || item.EndTime == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Data jadwal wajib diisi lengkap.")
	}
	conflict, err := h.repo.HasScheduleConflict(c.UserContext(), item)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "SCHEDULE_CONFLICT_CHECK_ERROR", "Gagal memeriksa bentrok jadwal.")
	}
	if conflict {
		return writeError(c, fiber.StatusConflict, "SCHEDULE_CONFLICT", "Jadwal bentrok dengan kelas, guru, atau ruang lain pada waktu tersebut.")
	}
	created, err := h.repo.CreateSchedule(c.UserContext(), item)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "SCHEDULE_CREATE_ERROR", "Gagal menyimpan jadwal pelajaran.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) ListTeachingDocuments(c *fiber.Ctx) error {
	items, err := h.repo.ListTeachingDocuments(c.UserContext(), strings.ToUpper(strings.TrimSpace(c.Query("status"))))
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "TEACHING_DOC_ERROR", "Gagal memuat daftar perangkat ajar.")
	}
	return writeOK(c, items)
}

func (h *Handler) GetReportCardProgress(c *fiber.Ctx) error {
	semester := 0
	if raw := strings.TrimSpace(c.Query("semester")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || (parsed != 1 && parsed != 2) {
			return writeError(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "Parameter semester harus bernilai 1 atau 2.")
		}
		semester = parsed
	}
	items, err := h.repo.GetReportCardProgress(c.UserContext(), strings.TrimSpace(c.Query("academicYear")), semester)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "REPORT_CARD_PROGRESS_ERROR", "Gagal memuat progres e-Rapor.")
	}
	return writeOK(c, items)
}

func (h *Handler) UpsertAttendance(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var input domain.AttendanceInput
	if err := c.BodyParser(&input); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data presensi tidak valid.")
	}
	input.Status = strings.ToUpper(strings.TrimSpace(input.Status))
	if input.StudentProfileID == "" || input.Date == "" || input.Status == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "studentProfileId, date, dan status wajib diisi.")
	}
	if err := h.repo.UpsertAttendance(c.UserContext(), input, p.ID); err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ATTENDANCE_SAVE_ERROR", "Gagal menyimpan presensi siswa.")
	}
	return writeOK(c, fiber.Map{"message": "Presensi berhasil disimpan."})
}

func (h *Handler) ListLeaveRequests(c *fiber.Ctx) error {
	items, err := h.repo.ListLeaveRequests(c.UserContext(), strings.ToUpper(strings.TrimSpace(c.Query("status"))))
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "LEAVE_REQUEST_ERROR", "Gagal memuat daftar izin siswa.")
	}
	return writeOK(c, items)
}

func (h *Handler) ListDisciplinePoints(c *fiber.Ctx) error {
	items, err := h.repo.ListDisciplinePoints(c.UserContext(), strings.TrimSpace(c.Query("studentProfileId")))
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "DISCIPLINE_POINT_ERROR", "Gagal memuat poin kedisiplinan.")
	}
	return writeOK(c, items)
}

func (h *Handler) ListExtracurriculars(c *fiber.Ctx) error {
	items, err := h.repo.ListExtracurriculars(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "EXTRACURRICULAR_ERROR", "Gagal memuat daftar ekstrakurikuler.")
	}
	return writeOK(c, items)
}

func (h *Handler) ListCounselingLogs(c *fiber.Ctx) error {
	items, err := h.repo.ListCounselingLogs(c.UserContext(), strings.TrimSpace(c.Query("studentProfileId")))
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "COUNSELING_LIST_ERROR", "Gagal memuat catatan konseling BK.")
	}
	return writeOK(c, items)
}

func (h *Handler) CreateCounselingLog(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var input domain.CounselingLogInput
	if err := c.BodyParser(&input); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data log BK tidak valid.")
	}
	input.RiskLevel = strings.ToUpper(strings.TrimSpace(input.RiskLevel))
	if input.RiskLevel == "" {
		input.RiskLevel = "LOW"
	}
	if input.StudentProfileID == "" || input.SessionDate == "" || input.Category == "" || input.Summary == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Data log BK wajib diisi lengkap.")
	}
	created, err := h.repo.CreateCounselingLog(c.UserContext(), p.ID, input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "COUNSELING_CREATE_ERROR", "Gagal menyimpan catatan konseling BK.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) GetMoodleCourses(c *fiber.Ctx) error {
	res, err := h.moodle.GetCourses(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusBadGateway, "MOODLE_UNAVAILABLE", "Layanan LMS Moodle sedang tidak tersedia.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    res.Payload,
		"meta":    fiber.Map{"cache": res.CacheStatus},
	})
}

func (h *Handler) GetMoodleAssignments(c *fiber.Ctx) error {
	res, err := h.moodle.GetAssignments(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusBadGateway, "MOODLE_UNAVAILABLE", "Layanan LMS Moodle sedang tidak tersedia.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    res.Payload,
		"meta":    fiber.Map{"cache": res.CacheStatus},
	})
}

func (h *Handler) GetMoodleSummary(c *fiber.Ctx) error {
	summary, err := h.moodle.GetDashboardSummary(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusBadGateway, "MOODLE_UNAVAILABLE", "Ringkasan LMS Moodle sedang tidak tersedia.")
	}
	return writeOK(c, summary)
}

func writeOK(c *fiber.Ctx, data any) error {
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    data,
	})
}

func writeError(c *fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(fiber.Map{
		"success": false,
		"error": fiber.Map{
			"code":    code,
			"message": message,
		},
	})
}
