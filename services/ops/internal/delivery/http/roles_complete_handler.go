package http

import (
	"context"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

// RegisterRolesCompleteRoutes melengkapi CRUD untuk FACILITIES, PR, ADMIN_STAFF, LIBRARIAN, dan LAB_STAFF.
func RegisterRolesCompleteRoutes(app *fiber.App, requireAuth fiber.Handler, repo *opspg.Repository, cache domain.CacheStore) {
	api := app.Group("/api/v1", requireAuth)

	invalidateCMS := func(ctx context.Context) {
		inv, ok := cache.(domain.CacheInvalidator)
		if !ok || inv == nil {
			return
		}
		for _, k := range []string{publicHomeCacheKey, publicArticlesCacheKey, publicAnnouncementsCacheKey} {
			if err := inv.DeleteKey(ctx, k); err != nil {
				slog.Warn("gagal menghapus cache CMS", slog.String("key", k), slog.Any("error", err))
			}
		}
	}

	// FACILITIES & LAB_STAFF
	fac := api.Group("/facilities")
	fac.Post("/assets", sharedmw.RequirePermission("assets.manage"), func(c *fiber.Ctx) error {
		var body struct {
			AssetCode string  `json:"assetCode"`
			Name      string  `json:"name"`
			Category  string  `json:"category"`
			Location  string  `json:"location"`
			Condition string  `json:"condition"`
			Notes     *string `json:"notes"`
		}
		if err := c.BodyParser(&body); err != nil || body.AssetCode == "" || body.Name == "" || body.Location == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "assetCode, name, dan location wajib diisi.")
		}
		if body.Condition == "" {
			body.Condition = "GOOD"
		}
		id, err := repo.CreateAsset(c.UserContext(), body.AssetCode, body.Name, body.Category, body.Location, strings.ToUpper(body.Condition), body.Notes)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "ASSET_CREATE_ERROR", "Gagal menambahkan aset.")
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": fiber.Map{"id": id}})
	})
	fac.Patch("/assets/:id", sharedmw.RequirePermission("assets.manage"), func(c *fiber.Ctx) error {
		var body struct {
			Name      string  `json:"name"`
			Location  string  `json:"location"`
			Condition string  `json:"condition"`
			Notes     *string `json:"notes"`
		}
		if err := c.BodyParser(&body); err != nil || body.Name == "" || body.Location == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "name dan location wajib diisi.")
		}
		if err := repo.UpdateAsset(c.UserContext(), c.Params("id"), body.Name, body.Location, strings.ToUpper(body.Condition), body.Notes); err != nil {
			return writeError(c, fiber.StatusNotFound, "ASSET_NOT_FOUND", "Aset tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"updated": true}})
	})
	fac.Delete("/assets/:id", sharedmw.RequirePermission("assets.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteAsset(c.UserContext(), c.Params("id")); err != nil {
			return writeError(c, fiber.StatusNotFound, "ASSET_NOT_FOUND", "Aset tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"deleted": true}})
	})
	fac.Patch("/bookings/:id", sharedmw.RequirePermission("bookings.manage"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			Status string `json:"status"`
		}
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format keputusan booking tidak valid.")
		}
		status := strings.ToUpper(strings.TrimSpace(body.Status))
		if status != "APPROVED" && status != "REJECTED" && status != "CANCELLED" {
			return writeError(c, fiber.StatusBadRequest, "INVALID_STATUS", "Status booking harus APPROVED, REJECTED, atau CANCELLED.")
		}
		if err := repo.DecideRoomBooking(c.UserContext(), c.Params("id"), p.ID, status); err != nil {
			return writeError(c, fiber.StatusNotFound, "BOOKING_NOT_FOUND", "Booking ruang tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"id": c.Params("id"), "status": status}})
	})
	fac.Get("/lab-logs", sharedmw.RequirePermission("facilities.manage"), func(c *fiber.Ctx) error {
		items, err := repo.ListLabUsageLogs(c.UserContext(), strings.TrimSpace(c.Query("labName")))
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "LAB_LOG_LIST_ERROR", "Gagal memuat log laboratorium.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": items})
	})
	fac.Post("/lab-logs", sharedmw.RequirePermission("facilities.manage"), func(c *fiber.Ctx) error {
		var body opspg.LabUsageLog
		if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.LabName) == "" || strings.TrimSpace(body.Purpose) == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "labName dan purpose wajib diisi.")
		}
		created, err := repo.CreateLabUsageLog(c.UserContext(), body)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "LAB_LOG_CREATE_ERROR", "Gagal menyimpan log laboratorium.")
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
	})

	// PR / CMS PATCH
	cms := api.Group("/cms", sharedmw.RequirePermission("cms.manage"))
	cms.Patch("/articles/:id", func(c *fiber.Ctx) error {
		var body struct {
			Title    string  `json:"title"`
			Excerpt  *string `json:"excerpt"`
			Content  string  `json:"content"`
			Category string  `json:"category"`
			Status   string  `json:"status"`
		}
		if err := c.BodyParser(&body); err != nil || body.Title == "" || body.Content == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "title dan content wajib diisi.")
		}
		if err := repo.UpdateArticle(c.UserContext(), c.Params("id"), body.Title, body.Excerpt, body.Content, body.Category, strings.ToUpper(body.Status)); err != nil {
			return writeError(c, fiber.StatusNotFound, "ARTICLE_NOT_FOUND", "Artikel tidak ditemukan.")
		}
		invalidateCMS(c.UserContext())
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"updated": true}})
	})
	cms.Patch("/hero-banners/:id", func(c *fiber.Ctx) error {
		var body struct {
			Title        string  `json:"title"`
			Subtitle     *string `json:"subtitle"`
			DisplayOrder int     `json:"displayOrder"`
			IsActive     bool    `json:"isActive"`
		}
		if err := c.BodyParser(&body); err != nil || body.Title == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "title wajib diisi.")
		}
		if err := repo.UpdateBanner(c.UserContext(), c.Params("id"), body.Title, body.Subtitle, body.DisplayOrder, body.IsActive); err != nil {
			return writeError(c, fiber.StatusNotFound, "BANNER_NOT_FOUND", "Banner tidak ditemukan.")
		}
		invalidateCMS(c.UserContext())
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"updated": true}})
	})
	cms.Patch("/announcements/:id", func(c *fiber.Ctx) error {
		var body struct {
			Title    string `json:"title"`
			Content  string `json:"content"`
			IsPinned bool   `json:"isPinned"`
		}
		if err := c.BodyParser(&body); err != nil || body.Title == "" || body.Content == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "title dan content wajib diisi.")
		}
		if err := repo.UpdateAnnouncement(c.UserContext(), c.Params("id"), body.Title, body.Content, body.IsPinned); err != nil {
			return writeError(c, fiber.StatusNotFound, "ANNOUNCEMENT_NOT_FOUND", "Pengumuman tidak ditemukan.")
		}
		invalidateCMS(c.UserContext())
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"updated": true}})
	})

	// ADMIN_STAFF PATCH/DELETE students, staff, letters
	admin := api.Group("/administration")
	admin.Patch("/students/:id", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		var body struct {
			Status  string  `json:"status"`
			ClassID *string `json:"classId"`
		}
		if err := c.BodyParser(&body); err != nil || body.Status == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "status wajib diisi.")
		}
		if err := repo.UpdateStudent(c.UserContext(), c.Params("id"), strings.ToUpper(body.Status), body.ClassID); err != nil {
			return writeError(c, fiber.StatusNotFound, "STUDENT_NOT_FOUND", "Data siswa tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"updated": true}})
	})
	admin.Delete("/students/:id", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteStudent(c.UserContext(), c.Params("id")); err != nil {
			return writeError(c, fiber.StatusNotFound, "STUDENT_NOT_FOUND", "Data siswa tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"deleted": true}})
	})
	admin.Patch("/staff/:id", sharedmw.RequirePermission("staff.manage"), func(c *fiber.Ctx) error {
		var body struct {
			EmploymentStatus string  `json:"employmentStatus"`
			PositionTitle    *string `json:"positionTitle"`
		}
		if err := c.BodyParser(&body); err != nil || body.EmploymentStatus == "" {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "employmentStatus wajib diisi.")
		}
		if err := repo.UpdateStaff(c.UserContext(), c.Params("id"), strings.ToUpper(body.EmploymentStatus), body.PositionTitle); err != nil {
			return writeError(c, fiber.StatusNotFound, "STAFF_NOT_FOUND", "Data GTK tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"updated": true}})
	})
	admin.Delete("/staff/:id", sharedmw.RequirePermission("staff.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteStaff(c.UserContext(), c.Params("id")); err != nil {
			return writeError(c, fiber.StatusNotFound, "STAFF_NOT_FOUND", "Data GTK tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"deleted": true}})
	})
	admin.Patch("/letters/:id/status", sharedmw.RequirePermission("letters.manage"), func(c *fiber.Ctx) error {
		var body struct {
			Status string `json:"status"`
		}
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format status surat tidak valid.")
		}
		status := strings.ToUpper(strings.TrimSpace(body.Status))
		if status != "DRAFT" && status != "WAITING_APPROVAL" && status != "ISSUED" && status != "REVOKED" {
			return writeError(c, fiber.StatusBadRequest, "INVALID_STATUS", "Status surat harus DRAFT, WAITING_APPROVAL, ISSUED, atau REVOKED.")
		}
		if err := repo.UpdateLetterStatus(c.UserContext(), c.Params("id"), status); err != nil {
			return writeError(c, fiber.StatusNotFound, "LETTER_NOT_FOUND", "Surat tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"id": c.Params("id"), "status": status}})
	})
	admin.Delete("/letters/:id", sharedmw.RequirePermission("letters.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteLetter(c.UserContext(), c.Params("id")); err != nil {
			return writeError(c, fiber.StatusNotFound, "LETTER_NOT_FOUND", "Surat tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"deleted": true}})
	})

	// LIBRARIAN PATCH/DELETE books
	lib := api.Group("/library", sharedmw.RequirePermission("library.manage"))
	lib.Patch("/books/:id", func(c *fiber.Ctx) error {
		var body domain.CreateBookInput
		if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Title) == "" || body.TotalCopies < 1 {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "title dan totalCopies (>=1) wajib valid.")
		}
		if err := repo.UpdateBook(c.UserContext(), c.Params("id"), body.Title, body.Author, body.Category, body.ShelfLocation, body.TotalCopies); err != nil {
			return writeError(c, fiber.StatusNotFound, "BOOK_NOT_FOUND", "Buku tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"updated": true}})
	})
	lib.Delete("/books/:id", func(c *fiber.Ctx) error {
		if err := repo.DeleteBook(c.UserContext(), c.Params("id")); err != nil {
			return writeError(c, fiber.StatusNotFound, "BOOK_NOT_FOUND", "Buku tidak ditemukan.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"deleted": true}})
	})
}
