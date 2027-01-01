package http

import (
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

// RegisterStudentAffairsCompleteRoutes melengkapi seluruh CRUD Wakabid Kesiswaan.
func RegisterStudentAffairsCompleteRoutes(app *fiber.App, requireAuth fiber.Handler, repo *acadpg.Repository) {
	sa := app.Group("/api/v1/student-affairs", requireAuth)

	// Discipline points PATCH & DELETE
	sa.Patch("/discipline-points/:id", sharedmw.RequirePermission("discipline.manage"), func(c *fiber.Ctx) error {
		var body struct {
			PointType   string `json:"pointType"`
			Category    string `json:"category"`
			Points      int    `json:"points"`
			Description string `json:"description"`
		}
		if err := c.BodyParser(&body); err != nil || body.Category == "" || body.Description == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "pointType, category, points, dan description wajib diisi.")
		}
		if err := repo.UpdateDisciplinePoint(c.UserContext(), c.Params("id"), strings.ToUpper(strings.TrimSpace(body.PointType)), body.Category, body.Points, body.Description); err != nil {
			return writeError(c, fiber.StatusNotFound, "DISCIPLINE_NOT_FOUND", "Data poin kedisiplinan tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	sa.Delete("/discipline-points/:id", sharedmw.RequirePermission("discipline.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteDisciplinePoint(c.UserContext(), c.Params("id")); err != nil {
			return writeError(c, fiber.StatusNotFound, "DISCIPLINE_NOT_FOUND", "Data poin kedisiplinan tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	// Extracurriculars PATCH, DELETE, list members, remove member
	sa.Patch("/extracurriculars/:id", sharedmw.RequirePermission("extracurriculars.manage"), func(c *fiber.Ctx) error {
		var body struct {
			Name     string  `json:"name"`
			Schedule *string `json:"schedule"`
			IsActive *bool   `json:"isActive"`
		}
		if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Nama ekstrakurikuler wajib diisi.")
		}
		active := true
		if body.IsActive != nil {
			active = *body.IsActive
		}
		if err := repo.UpdateExtracurricular(c.UserContext(), c.Params("id"), body.Name, body.Schedule, active); err != nil {
			return writeError(c, fiber.StatusNotFound, "EXTRA_NOT_FOUND", "Ekstrakurikuler tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	sa.Delete("/extracurriculars/:id", sharedmw.RequirePermission("extracurriculars.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteExtracurricular(c.UserContext(), c.Params("id")); err != nil {
			return writeError(c, fiber.StatusNotFound, "EXTRA_NOT_FOUND", "Ekstrakurikuler tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	sa.Get("/extracurriculars/:id/members", func(c *fiber.Ctx) error {
		items, err := repo.ListExtracurricularMembers(c.UserContext(), c.Params("id"))
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "EXTRA_MEMBERS_ERROR", "Gagal memuat anggota ekstrakurikuler.")
		}
		return writeOK(c, items)
	})

	sa.Delete("/extracurriculars/:id/members/:studentId", sharedmw.RequirePermission("extracurriculars.manage"), func(c *fiber.Ctx) error {
		if err := repo.RemoveExtracurricularMember(c.UserContext(), c.Params("id"), c.Params("studentId")); err != nil {
			return writeError(c, fiber.StatusNotFound, "EXTRA_MEMBER_NOT_FOUND", "Anggota ekstrakurikuler tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"removed": true})
	})

	// Leave request approval by Student Affairs
	sa.Patch("/leave-requests/:id", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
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
		if err := repo.ReviewLeaveRequestAny(c.UserContext(), c.Params("id"), p.ID, status); err != nil {
			return writeError(c, fiber.StatusNotFound, "LEAVE_NOT_FOUND", "Pengajuan izin tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "status": status})
	})

	// Achievements CRUD
	sa.Get("/achievements", func(c *fiber.Ctx) error {
		items, err := repo.ListAchievements(c.UserContext(), strings.TrimSpace(c.Query("studentProfileId")))
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "ACHIEVEMENT_LIST_ERROR", "Gagal memuat prestasi siswa.")
		}
		return writeOK(c, items)
	})

	sa.Post("/achievements", sharedmw.RequirePermission("discipline.manage"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body acadpg.StudentAchievement
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format prestasi siswa tidak valid.")
		}
		body.Level = strings.ToUpper(strings.TrimSpace(body.Level))
		if body.StudentProfileID == "" || strings.TrimSpace(body.Title) == "" || body.Level == "" || body.RankLabel == "" || body.EventDate == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Data prestasi wajib diisi lengkap.")
		}
		created, err := repo.CreateAchievement(c.UserContext(), p.ID, body)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "ACHIEVEMENT_CREATE_ERROR", "Gagal menyimpan prestasi siswa.")
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
	})

	sa.Patch("/achievements/:id", sharedmw.RequirePermission("discipline.manage"), func(c *fiber.Ctx) error {
		var body acadpg.StudentAchievement
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format prestasi siswa tidak valid.")
		}
		body.Level = strings.ToUpper(strings.TrimSpace(body.Level))
		if err := repo.UpdateAchievement(c.UserContext(), c.Params("id"), body); err != nil {
			return writeError(c, fiber.StatusNotFound, "ACHIEVEMENT_NOT_FOUND", "Prestasi siswa tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	sa.Delete("/achievements/:id", sharedmw.RequirePermission("discipline.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteAchievement(c.UserContext(), c.Params("id")); err != nil {
			return writeError(c, fiber.StatusNotFound, "ACHIEVEMENT_NOT_FOUND", "Prestasi siswa tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	// PPDB & MPLS
	sa.Get("/ppdb-mpls", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		items, err := repo.ListPPDBMPLS(c.UserContext(), strings.ToUpper(strings.TrimSpace(c.Query("programType"))), strings.TrimSpace(c.Query("academicYear")))
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "PPDB_MPLS_LIST_ERROR", "Gagal memuat data PPDB/MPLS.")
		}
		return writeOK(c, items)
	})

	sa.Post("/ppdb-mpls", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		var body acadpg.PPDBMPLSRecord
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data PPDB/MPLS tidak valid.")
		}
		body.ProgramType = strings.ToUpper(strings.TrimSpace(body.ProgramType))
		if strings.TrimSpace(body.FullName) == "" || (body.ProgramType != "PPDB" && body.ProgramType != "MPLS") || body.AcademicYear == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "fullName, programType (PPDB/MPLS), dan academicYear wajib diisi.")
		}
		created, err := repo.CreatePPDBMPLS(c.UserContext(), body)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "PPDB_MPLS_CREATE_ERROR", "Gagal menyimpan data PPDB/MPLS.")
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
	})

	sa.Patch("/ppdb-mpls/:id/status", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		var body struct {
			Status string `json:"status"`
		}
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format status PPDB/MPLS tidak valid.")
		}
		if err := repo.UpdatePPDBMPLSStatus(c.UserContext(), c.Params("id"), strings.ToUpper(strings.TrimSpace(body.Status))); err != nil {
			return writeError(c, fiber.StatusNotFound, "PPDB_MPLS_NOT_FOUND", "Data PPDB/MPLS tidak ditemukan.")
		}
		return writeOK(c, fiber.Map{"id": c.Params("id"), "status": strings.ToUpper(strings.TrimSpace(body.Status))})
	})

	// Counseling referrals (Kesiswaan -> BK, tanpa membuka privasi counseling_logs)
	sa.Get("/counseling-referrals", sharedmw.RequirePermission("discipline.manage"), func(c *fiber.Ctx) error {
		items, err := repo.ListCounselingReferrals(c.UserContext(), strings.ToUpper(strings.TrimSpace(c.Query("status"))))
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "REFERRAL_LIST_ERROR", "Gagal memuat daftar rujukan BK.")
		}
		return writeOK(c, items)
	})

	sa.Post("/counseling-referrals", sharedmw.RequirePermission("discipline.manage"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body acadpg.CounselingReferral
		if err := c.BodyParser(&body); err != nil || body.StudentProfileID == "" || strings.TrimSpace(body.Reason) == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "studentProfileId dan reason wajib diisi.")
		}
		body.Urgency = strings.ToUpper(strings.TrimSpace(body.Urgency))
		created, err := repo.CreateCounselingReferral(c.UserContext(), p.ID, body)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "REFERRAL_CREATE_ERROR", "Gagal membuat rujukan ke BK.")
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
	})
}
