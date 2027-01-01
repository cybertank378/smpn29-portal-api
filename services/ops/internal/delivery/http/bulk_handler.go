package http

import (
	"fmt"
	"mime"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/csvutil"
	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

const (
	maxBulkImportRows = 1000
	maxExportRows     = 5000
)

// RegisterBulkRoutes memasang endpoint import & export massal untuk siswa, GTK, dan katalog buku.
func RegisterBulkRoutes(app *fiber.App, requireAuth fiber.Handler, repo *opspg.Repository) {
	api := app.Group("/api/v1", requireAuth)

	// Students bulk import & CSV export
	api.Post("/administration/students/bulk", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		var body struct {
			Items []opspg.BulkStudentInput `json:"items"`
		}
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data import siswa tidak valid.")
		}
		if len(body.Items) == 0 || len(body.Items) > maxBulkImportRows {
			return writeError(c, fiber.StatusBadRequest, "INVALID_BATCH_SIZE", "Jumlah baris import siswa harus 1–1.000.")
		}

		valid := make([]opspg.BulkStudentInput, 0, len(body.Items))
		errs := make([]string, 0)
		for i, item := range body.Items {
			item.Gender = strings.ToUpper(strings.TrimSpace(item.Gender))
			if item.UserID == "" || item.NIS == "" || (item.Gender != "L" && item.Gender != "P") {
				errs = append(errs, fmt.Sprintf("baris %d: userId, nis, dan gender (L/P) wajib valid", i+1))
				continue
			}
			valid = append(valid, item)
		}
		inserted, err := repo.BulkInsertStudents(c.UserContext(), valid)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "BULK_STUDENTS_ERROR", "Gagal memproses import data siswa.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"inserted": inserted, "failed": len(errs), "errors": errs}})
	})

	api.Get("/administration/students/export", sharedmw.RequirePermission("students.manage"), func(c *fiber.Ctx) error {
		items, _, err := repo.ListStudents(c.UserContext(), domain.Pagination{Page: 1, Limit: maxExportRows})
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "EXPORT_STUDENTS_ERROR", "Gagal mengekspor data siswa.")
		}
		headers := []string{"NIS", "NISN", "Nama Lengkap", "Gender", "Kelas", "Status"}
		rows := make([][]string, 0, len(items))
		for _, s := range items {
			nisn, className := "", ""
			if s.NISN != nil {
				nisn = *s.NISN
			}
			if s.ClassName != nil {
				className = *s.ClassName
			}
			rows = append(rows, []string{s.NIS, nisn, s.FullName, s.Gender, className, s.Status})
		}
		return sendSafeCSV(c, "export-siswa.csv", headers, rows)
	})

	// Staff bulk import & CSV export
	api.Post("/administration/staff/bulk", sharedmw.RequirePermission("staff.manage"), func(c *fiber.Ctx) error {
		var body struct {
			Items []opspg.BulkStaffInput `json:"items"`
		}
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data import GTK tidak valid.")
		}
		if len(body.Items) == 0 || len(body.Items) > maxBulkImportRows {
			return writeError(c, fiber.StatusBadRequest, "INVALID_BATCH_SIZE", "Jumlah baris import GTK harus 1–1.000.")
		}

		valid := make([]opspg.BulkStaffInput, 0, len(body.Items))
		errs := make([]string, 0)
		for i, item := range body.Items {
			item.EmploymentStatus = strings.ToUpper(strings.TrimSpace(item.EmploymentStatus))
			if item.UserID == "" {
				errs = append(errs, fmt.Sprintf("baris %d: userId wajib diisi", i+1))
				continue
			}
			valid = append(valid, item)
		}
		inserted, err := repo.BulkInsertStaff(c.UserContext(), valid)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "BULK_STAFF_ERROR", "Gagal memproses import data GTK.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"inserted": inserted, "failed": len(errs), "errors": errs}})
	})

	api.Get("/administration/staff/export", sharedmw.RequirePermission("staff.manage"), func(c *fiber.Ctx) error {
		items, _, err := repo.ListStaff(c.UserContext(), domain.Pagination{Page: 1, Limit: maxExportRows})
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "EXPORT_STAFF_ERROR", "Gagal mengekspor data GTK.")
		}
		headers := []string{"NIP", "NUPTK", "Nama Lengkap", "Status Kepegawaian", "Jabatan"}
		rows := make([][]string, 0, len(items))
		for _, st := range items {
			nip, nuptk, pos := "", "", ""
			if st.NIP != nil {
				nip = *st.NIP
			}
			if st.NUPTK != nil {
				nuptk = *st.NUPTK
			}
			if st.PositionTitle != nil {
				pos = *st.PositionTitle
			}
			rows = append(rows, []string{nip, nuptk, st.FullName, st.EmploymentStatus, pos})
		}
		return sendSafeCSV(c, "export-gtk.csv", headers, rows)
	})

	// Library books bulk import & CSV export (khusus LIBRARIAN / ADMIN)
	api.Post("/library/books/bulk", sharedmw.RequirePermission("library.manage"), func(c *fiber.Ctx) error {
		var body struct {
			Items []domain.CreateBookInput `json:"items"`
		}
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data import buku tidak valid.")
		}
		if len(body.Items) == 0 || len(body.Items) > maxBulkImportRows {
			return writeError(c, fiber.StatusBadRequest, "INVALID_BATCH_SIZE", "Jumlah baris import buku harus 1–1.000.")
		}

		valid := make([]domain.CreateBookInput, 0, len(body.Items))
		errs := make([]string, 0)
		for i, item := range body.Items {
			if strings.TrimSpace(item.Title) == "" || item.TotalCopies < 1 {
				errs = append(errs, fmt.Sprintf("baris %d: judul dan totalCopies (>=1) wajib valid", i+1))
				continue
			}
			valid = append(valid, item)
		}
		inserted, err := repo.BulkInsertBooks(c.UserContext(), valid)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "BULK_BOOKS_ERROR", "Gagal memproses import katalog buku.")
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"inserted": inserted, "failed": len(errs), "errors": errs}})
	})

	api.Get("/library/books/export", sharedmw.RequirePermission("library.manage"), func(c *fiber.Ctx) error {
		items, _, err := repo.ListLibraryBooks(c.UserContext(), domain.Pagination{Page: 1, Limit: maxExportRows})
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "EXPORT_BOOKS_ERROR", "Gagal mengekspor katalog buku.")
		}
		headers := []string{"ISBN", "Judul", "Penulis", "Kategori", "Lokasi Rak", "Total", "Tersedia"}
		rows := make([][]string, 0, len(items))
		for _, b := range items {
			isbn, author, cat, shelf := "", "", "", ""
			if b.ISBN != nil {
				isbn = *b.ISBN
			}
			if b.Author != nil {
				author = *b.Author
			}
			if b.Category != nil {
				cat = *b.Category
			}
			if b.ShelfLocation != nil {
				shelf = *b.ShelfLocation
			}
			rows = append(rows, []string{isbn, b.Title, author, cat, shelf, strconv.Itoa(b.TotalCopies), strconv.Itoa(b.AvailableCopies)})
		}
		return sendSafeCSV(c, "export-buku-perpustakaan.csv", headers, rows)
	})
}

func sendSafeCSV(c *fiber.Ctx, filename string, headers []string, rows [][]string) error {
	payload, err := csvutil.Encode(headers, rows)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "CSV_ENCODE_ERROR", "Gagal menyusun file CSV.")
	}
	c.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
	if disp := mime.FormatMediaType("attachment", map[string]string{"filename": filename}); disp != "" {
		c.Set(fiber.HeaderContentDisposition, disp)
	}
	c.Set("Cache-Control", "private, no-store")
	return c.Send(payload)
}
