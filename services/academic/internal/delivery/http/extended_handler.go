package http

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

func (h *Handler) registerExtendedRoutes(api fiber.Router) {
	// Curriculum verification
	api.Patch("/curriculum/teaching-documents/:id/verify",
		sharedmw.RequirePermission("curriculum.manage"),
		h.VerifyTeachingDocument,
	)

	// Student Affairs extended
	api.Get("/student-affairs/attendances/summary", h.GetAttendanceSummary)
	api.Post("/student-affairs/discipline-points", sharedmw.RequirePermission("discipline.manage"), h.CreateDisciplinePoint)
	api.Post("/student-affairs/extracurriculars", sharedmw.RequirePermission("extracurriculars.manage"), h.CreateExtracurricular)
	api.Post("/student-affairs/extracurriculars/:id/members", sharedmw.RequirePermission("extracurriculars.manage"), h.AddExtracurricularMember)

	// Counseling at-risk (isolated RBAC)
	api.Get("/counseling/at-risk", requireCounselingAccess(), h.ListAtRiskStudents)

	// Teacher
	teacher := api.Group("/teacher")
	teacher.Get("/schedules/today", h.ListTeacherSchedulesToday)
	teacher.Get("/journals", h.ListJournals)
	teacher.Post("/journals", h.CreateJournal)
	teacher.Post("/attendances", sharedmw.RequirePermission("attendance.write"), h.UpsertAttendance)

	// Homeroom (scoped by scopeClassId)
	homeroom := api.Group("/homeroom")
	homeroom.Get("/students", h.ListHomeroomStudents)
	homeroom.Get("/leave-requests", h.ListHomeroomLeaveRequests)
	homeroom.Patch("/leave-requests/:id", h.ReviewHomeroomLeaveRequest)

	// Student
	student := api.Group("/student")
	student.Get("/overview", h.GetStudentOverview)
	student.Get("/report-cards", h.ListStudentReportCards)

	// Parent (verified via parent_student_links)
	parent := api.Group("/parent")
	parent.Get("/children", h.ListParentChildren)
	parent.Get("/children/:studentId/overview", h.GetChildOverview)
	parent.Post("/leave-requests", h.CreateParentLeaveRequest)

	// Moodle Bridge grades
	api.Get("/moodle-bridge/grades", h.GetMoodleGrades)
}

func (h *Handler) VerifyTeachingDocument(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var body struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format status verifikasi tidak valid.")
	}
	status := strings.ToUpper(strings.TrimSpace(body.Status))
	if status != "APPROVED" && status != "REJECTED" {
		return writeError(c, fiber.StatusBadRequest, "INVALID_STATUS", "Status verifikasi harus APPROVED atau REJECTED.")
	}
	if err := h.repo.VerifyTeachingDocument(c.UserContext(), c.Params("id"), p.ID, status); err != nil {
		return writeError(c, fiber.StatusInternalServerError, "VERIFY_DOC_ERROR", "Gagal memverifikasi perangkat ajar.")
	}
	return writeOK(c, fiber.Map{"id": c.Params("id"), "status": status})
}

func (h *Handler) GetAttendanceSummary(c *fiber.Ctx) error {
	date := strings.TrimSpace(c.Query("date"))
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	summary, err := h.repo.GetAttendanceSummary(c.UserContext(), date)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ATTENDANCE_SUMMARY_ERROR", "Gagal memuat ringkasan presensi.")
	}
	return writeOK(c, summary)
}

func (h *Handler) CreateDisciplinePoint(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var input domain.DisciplinePoint
	if err := c.BodyParser(&input); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format poin kedisiplinan tidak valid.")
	}
	input.PointType = strings.ToUpper(strings.TrimSpace(input.PointType))
	if input.StudentProfileID == "" || input.Category == "" || input.OccurredOn == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Data poin kedisiplinan wajib diisi lengkap.")
	}
	created, err := h.repo.CreateDisciplinePoint(c.UserContext(), p.ID, input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "DISCIPLINE_CREATE_ERROR", "Gagal menyimpan poin kedisiplinan.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) CreateExtracurricular(c *fiber.Ctx) error {
	var input domain.ExtracurricularItem
	if err := c.BodyParser(&input); err != nil || strings.TrimSpace(input.Name) == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Nama ekstrakurikuler wajib diisi.")
	}
	created, err := h.repo.CreateExtracurricular(c.UserContext(), input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "EXTRACURRICULAR_CREATE_ERROR", "Gagal menyimpan ekstrakurikuler.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) AddExtracurricularMember(c *fiber.Ctx) error {
	var body struct {
		StudentProfileID string `json:"studentProfileId"`
		AcademicYear     string `json:"academicYear"`
		Role             string `json:"role"`
	}
	if err := c.BodyParser(&body); err != nil || body.StudentProfileID == "" || body.AcademicYear == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "studentProfileId dan academicYear wajib diisi.")
	}
	if body.Role == "" {
		body.Role = "MEMBER"
	}
	if err := h.repo.AddExtracurricularMember(c.UserContext(), c.Params("id"), body.StudentProfileID, body.AcademicYear, body.Role); err != nil {
		return writeError(c, fiber.StatusInternalServerError, "EXTRA_MEMBER_ERROR", "Gagal menambahkan anggota ekstrakurikuler.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": fiber.Map{"added": true}})
}

func (h *Handler) ListAtRiskStudents(c *fiber.Ctx) error {
	items, err := h.repo.ListAtRiskStudents(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "AT_RISK_ERROR", "Gagal memuat daftar rujukan siswa berisiko.")
	}
	return writeOK(c, items)
}

func (h *Handler) ListTeacherSchedulesToday(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	items, err := h.repo.ListTeacherSchedulesToday(c.UserContext(), p.ID, isoWeekday(time.Now()))
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "TEACHER_SCHEDULE_ERROR", "Gagal memuat jadwal mengajar hari ini.")
	}
	return writeOK(c, items)
}

func (h *Handler) ListJournals(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	items, err := h.repo.ListJournals(c.UserContext(), p.ID)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "JOURNAL_LIST_ERROR", "Gagal memuat jurnal mengajar.")
	}
	return writeOK(c, items)
}

func (h *Handler) CreateJournal(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var j domain.LessonJournal
	if err := c.BodyParser(&j); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format jurnal mengajar tidak valid.")
	}
	if j.ScheduleID == "" || j.LessonDate == "" || strings.TrimSpace(j.Topic) == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "scheduleId, lessonDate, dan topic wajib diisi.")
	}
	created, err := h.repo.CreateJournal(c.UserContext(), p.ID, j)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "JOURNAL_CREATE_ERROR", "Gagal menyimpan jurnal mengajar.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) resolveHomeroomScope(c *fiber.Ctx) (string, bool) {
	p, ok := sharedmw.CurrentPrincipal(c)
	if !ok {
		return "", false
	}
	requested := strings.TrimSpace(c.Query("classId"))
	if p.ScopeClassID != nil && *p.ScopeClassID != "" {
		if requested != "" && requested != *p.ScopeClassID && !p.HasPermission("*") {
			return "", false
		}
		return *p.ScopeClassID, true
	}
	if requested != "" && (p.HasPermission("*") || p.HasPermission("class.all")) {
		return requested, true
	}
	return "", false
}

func (h *Handler) ListHomeroomStudents(c *fiber.Ctx) error {
	classID, allowed := h.resolveHomeroomScope(c)
	if !allowed {
		return writeError(c, fiber.StatusForbidden, "FORBIDDEN_CLASS_SCOPE", "Akses siswa dibatasi pada rombel Wali Kelas Anda.")
	}
	items, err := h.repo.ListHomeroomStudents(c.UserContext(), classID)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "HOMEROOM_STUDENTS_ERROR", "Gagal memuat daftar siswa rombel.")
	}
	return writeOK(c, items)
}

func (h *Handler) ListHomeroomLeaveRequests(c *fiber.Ctx) error {
	classID, allowed := h.resolveHomeroomScope(c)
	if !allowed {
		return writeError(c, fiber.StatusForbidden, "FORBIDDEN_CLASS_SCOPE", "Akses izin dibatasi pada rombel Wali Kelas Anda.")
	}
	items, err := h.repo.ListHomeroomLeaveRequests(c.UserContext(), classID, strings.ToUpper(strings.TrimSpace(c.Query("status"))))
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "HOMEROOM_LEAVE_ERROR", "Gagal memuat daftar izin rombel.")
	}
	return writeOK(c, items)
}

func (h *Handler) ReviewHomeroomLeaveRequest(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	classID, allowed := h.resolveHomeroomScope(c)
	if !allowed {
		return writeError(c, fiber.StatusForbidden, "FORBIDDEN_CLASS_SCOPE", "Anda hanya berwenang memvalidasi izin siswa pada rombel Anda.")
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format validasi izin tidak valid.")
	}
	status := strings.ToUpper(strings.TrimSpace(body.Status))
	if status != "APPROVED" && status != "REJECTED" {
		return writeError(c, fiber.StatusBadRequest, "INVALID_STATUS", "Status validasi harus APPROVED atau REJECTED.")
	}
	if err := h.repo.ReviewLeaveRequest(c.UserContext(), c.Params("id"), classID, p.ID, status); err != nil {
		return writeError(c, fiber.StatusNotFound, "LEAVE_NOT_FOUND", "Pengajuan izin tidak ditemukan pada rombel Anda.")
	}
	return writeOK(c, fiber.Map{"id": c.Params("id"), "status": status})
}

func (h *Handler) GetStudentOverview(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	ov, err := h.repo.GetStudentOverviewByUserID(c.UserContext(), p.ID, isoWeekday(time.Now()))
	if err != nil {
		return writeError(c, fiber.StatusNotFound, "STUDENT_OVERVIEW_ERROR", "Ringkasan profil siswa tidak ditemukan.")
	}
	return writeOK(c, ov)
}

func (h *Handler) ListStudentReportCards(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	items, err := h.repo.ListStudentReportCards(c.UserContext(), p.ID)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "STUDENT_REPORT_ERROR", "Gagal memuat daftar e-Rapor siswa.")
	}
	return writeOK(c, items)
}

func (h *Handler) ListParentChildren(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	items, err := h.repo.ListParentChildren(c.UserContext(), p.ID)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "PARENT_CHILDREN_ERROR", "Gagal memuat daftar profil anak.")
	}
	return writeOK(c, items)
}

func (h *Handler) GetChildOverview(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	studentID := c.Params("studentId")
	linked, err := h.repo.IsParentOfStudent(c.UserContext(), p.ID, studentID)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "PARENT_VERIFY_ERROR", "Gagal memverifikasi relasi orang tua-anak.")
	}
	if !linked {
		return writeError(c, fiber.StatusForbidden, "FORBIDDEN_CHILD_ACCESS", "Anda tidak memiliki akses ke data siswa ini.")
	}
	ov, err := h.repo.GetChildOverview(c.UserContext(), studentID, isoWeekday(time.Now()))
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "CHILD_OVERVIEW_ERROR", "Gagal memuat ringkasan data anak.")
	}
	return writeOK(c, ov)
}

func (h *Handler) CreateParentLeaveRequest(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var input domain.CreateLeaveRequestInput
	if err := c.BodyParser(&input); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format pengajuan izin tidak valid.")
	}
	input.ReasonType = strings.ToUpper(strings.TrimSpace(input.ReasonType))
	if input.StudentProfileID == "" || input.StartDate == "" || input.EndDate == "" || strings.TrimSpace(input.ReasonDetail) == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Data pengajuan izin wajib diisi lengkap.")
	}
	linked, err := h.repo.IsParentOfStudent(c.UserContext(), p.ID, input.StudentProfileID)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "PARENT_VERIFY_ERROR", "Gagal memverifikasi relasi orang tua-anak.")
	}
	if !linked {
		return writeError(c, fiber.StatusForbidden, "FORBIDDEN_CHILD_ACCESS", "Anda hanya dapat mengajukan izin untuk anak yang tertaut.")
	}
	created, err := h.repo.CreateLeaveRequest(c.UserContext(), p.ID, input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "LEAVE_CREATE_ERROR", "Gagal menyimpan pengajuan izin online.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) GetMoodleGrades(c *fiber.Ctx) error {
	res, err := h.moodle.GetGrades(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusBadGateway, "MOODLE_UNAVAILABLE", "Ringkasan nilai LMS Moodle sedang tidak tersedia.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    res.Payload,
		"meta":    fiber.Map{"cache": res.CacheStatus},
	})
}

func isoWeekday(t time.Time) int {
	wd := int(t.Weekday())
	if wd == 0 {
		return 7
	}
	return wd
}
