package http

import (
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

// RegisterRolesCompleteRoutes melengkapi CRUD untuk PRINCIPAL, CURRICULUM, TEACHER, dan COUNSELOR.
func RegisterRolesCompleteRoutes(app *fiber.App, requireAuth fiber.Handler, repo *acadpg.Repository) {
	api := app.Group("/api/v1", requireAuth)

	// PRINCIPAL: Supervisi & PKKS
	exec := api.Group("/executive", sharedmw.RequirePermission("executive.view"))
	exec.Get("/supervisions", func(c *fiber.Ctx) error {
		items, err := repo.ListSupervisions(c.UserContext(), strings.TrimSpace(c.Query("academicYear")))
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "SUPERVISION_LIST_ERROR", "Gagal memuat data supervisi/PKKS.")
		}
		return writeOK(c, items)
	})
	exec.Post("/supervisions", sharedmw.RequirePermission("approvals.manage"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body acadpg.SupervisionRecord
		if err := c.BodyParser(&body); err != nil || body.TeacherID == "" || body.AcademicYear == "" || body.VisitDate == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "teacherId, academicYear, semester, dan visitDate wajib diisi.")
		}
		created, err := repo.CreateSupervision(c.UserContext(), p.ID, body)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "SUPERVISION_CREATE_ERROR", "Gagal menyimpan jadwal supervisi/PKKS.")
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
	})
	exec.Patch("/supervisions/:id", sharedmw.RequirePermission("approvals.manage"), func(c *fiber.Ctx) error {
		var body struct {
			Score  *float64 `json:"score"`
			Notes  *string  `json:"notes"`
			Status string   `json:"status"`
		}
		if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Status) == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "status wajib diisi.")
		}
		if err := repo.UpdateSupervision(c.UserContext(), c.Params("id"), body.Score, body.Notes, strings.ToUpper(strings.TrimSpace(body.Status))); err != nil {
			return writeError(c, fiber.StatusNotFound, "SUPERVISION_NOT_FOUND", "Data supervisi tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	// CURRICULUM: PATCH & DELETE schedules
	api.Patch("/curriculum/schedules/:id", sharedmw.RequirePermission("schedules.manage"), func(c *fiber.Ctx) error {
		var body struct {
			RoomName  string `json:"roomName"`
			DayOfWeek int    `json:"dayOfWeek"`
			StartTime string `json:"startTime"`
			EndTime   string `json:"endTime"`
		}
		if err := c.BodyParser(&body); err != nil || body.StartTime == "" || body.EndTime == "" || body.DayOfWeek < 1 || body.DayOfWeek > 7 {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "dayOfWeek (1-7), startTime, dan endTime wajib valid.")
		}
		if err := repo.UpdateSchedule(c.UserContext(), c.Params("id"), body.RoomName, body.StartTime, body.EndTime, body.DayOfWeek); err != nil {
			return writeError(c, fiber.StatusNotFound, "SCHEDULE_NOT_FOUND", "Jadwal tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})
	api.Delete("/curriculum/schedules/:id", sharedmw.RequirePermission("schedules.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteSchedule(c.UserContext(), c.Params("id")); err != nil {
			return writeError(c, fiber.StatusNotFound, "SCHEDULE_NOT_FOUND", "Jadwal tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	// TEACHER: submit teaching document + PATCH/DELETE journal
	api.Post("/teacher/teaching-documents", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			SubjectID    string `json:"subjectId"`
			GradeLevel   int    `json:"gradeLevel"`
			AcademicYear string `json:"academicYear"`
			Semester     int    `json:"semester"`
			DocType      string `json:"docType"`
			Title        string `json:"title"`
			FileKey      string `json:"fileKey"`
		}
		if err := c.BodyParser(&body); err != nil || body.SubjectID == "" || body.Title == "" || body.FileKey == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "subjectId, title, dan fileKey wajib diisi.")
		}
		if body.DocType == "" {
			body.DocType = "MODUL_AJAR"
		}
		id, err := repo.CreateTeacherTeachingDocument(c.UserContext(), p.ID, body.SubjectID, body.GradeLevel, body.AcademicYear, body.Semester, strings.ToUpper(body.DocType), body.Title, body.FileKey)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "TEACHING_DOC_CREATE_ERROR", "Gagal menyimpan perangkat ajar.")
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": fiber.Map{"id": id, "status": "SUBMITTED"}})
	})
	api.Patch("/teacher/journals/:id", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			Topic       string  `json:"topic"`
			Notes       *string `json:"notes"`
			AbsentCount int     `json:"absentCount"`
		}
		if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Topic) == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "topic wajib diisi.")
		}
		if err := repo.UpdateJournal(c.UserContext(), c.Params("id"), p.ID, body.Topic, body.Notes, body.AbsentCount); err != nil {
			return writeError(c, fiber.StatusNotFound, "JOURNAL_NOT_FOUND", "Jurnal mengajar tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})
	api.Delete("/teacher/journals/:id", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		if err := repo.DeleteJournal(c.UserContext(), c.Params("id"), p.ID); err != nil {
			return writeError(c, fiber.StatusNotFound, "JOURNAL_NOT_FOUND", "Jurnal mengajar tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	// COUNSELOR (isolasi RBAC ketat tanpa bypass wildcard *)
	counsel := api.Group("/counseling", requireCounselingAccess())
	counsel.Patch("/logs/:id", func(c *fiber.Ctx) error {
		var body struct {
			RiskLevel  string  `json:"riskLevel"`
			Summary    string  `json:"summary"`
			ActionPlan *string `json:"actionPlan"`
			Status     string  `json:"status"`
		}
		if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Summary) == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "summary, riskLevel, dan status wajib diisi.")
		}
		if body.RiskLevel == "" {
			body.RiskLevel = "LOW"
		}
		if body.Status == "" {
			body.Status = "OPEN"
		}
		if err := repo.UpdateCounselingLog(c.UserContext(), c.Params("id"), strings.ToUpper(body.RiskLevel), body.Summary, body.ActionPlan, strings.ToUpper(body.Status)); err != nil {
			return writeError(c, fiber.StatusNotFound, "COUNSELING_LOG_NOT_FOUND", "Catatan BK tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})
	counsel.Delete("/logs/:id", func(c *fiber.Ctx) error {
		if err := repo.DeleteCounselingLog(c.UserContext(), c.Params("id")); err != nil {
			return writeError(c, fiber.StatusNotFound, "COUNSELING_LOG_NOT_FOUND", "Catatan BK tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})
	counsel.Patch("/referrals/:id/status", func(c *fiber.Ctx) error {
		var body struct {
			Status string `json:"status"`
		}
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format status rujukan tidak valid.")
		}
		status := strings.ToUpper(strings.TrimSpace(body.Status))
		if status != "OPEN" && status != "ACCEPTED" && status != "CLOSED" {
			return writeError(c, fiber.StatusBadRequest, "INVALID_STATUS", "Status rujukan harus OPEN, ACCEPTED, atau CLOSED.")
		}
		if err := repo.UpdateCounselingReferralStatus(c.UserContext(), c.Params("id"), status); err != nil {
			return writeError(c, fiber.StatusNotFound, "REFERRAL_NOT_FOUND", "Rujukan BK tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "status": status})
	})
}
