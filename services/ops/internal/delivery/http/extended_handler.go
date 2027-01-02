package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

const (
	publicArticlesCacheKey      = "ops:cms:public:articles"
	publicAnnouncementsCacheKey = "ops:cms:public:announcements"
	maxUploadBytes              = 10 << 20 // 10 MiB
)

var allowedUploadMIMEs = map[string]string{
	"application/pdf": ".pdf",
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
}

func (h *Handler) SetExtendedRepo(ext domain.OpsExtendedRepository) {
	h.extRepo = ext
}

func (h *Handler) registerExtendedRoutes(api fiber.Router, requireAuth fiber.Handler) {
	if h.extRepo == nil {
		return
	}

	// Portal Publik tambahan (tanpa auth, cache Redis)
	pub := api.Group("/public")
	pub.Get("/articles", h.ListPublicArticles)
	pub.Get("/articles/:slug", h.GetPublicArticleBySlug)
	pub.Get("/announcements", h.ListPublicAnnouncements)
	pub.Get("/ppdb", h.GetPublicPPDB)
	pub.Get("/letters/verify/:qrToken", h.VerifyLetterQR)

	// CMS / Humas (VICE_PRINCIPAL_PR / ADMIN — invalidate cache publik otomatis)
	cms := api.Group("/cms", requireAuth, sharedmw.RequirePermission("cms.manage"))
	cms.Post("/articles", h.CreateCMSArticle)
	cms.Delete("/articles/:id", h.DeleteCMSArticle)
	cms.Post("/hero-banners", h.CreateCMSBanner)
	cms.Delete("/hero-banners/:id", h.DeleteCMSBanner)
	cms.Post("/announcements", h.CreateCMSAnnouncement)
	cms.Delete("/announcements/:id", h.DeleteCMSAnnouncement)
	cms.Get("/alumni", h.ListCMSAlumni)
	cms.Post("/alumni", h.CreateCMSAlumni)
	cms.Get("/feedbacks", h.ListCMSFeedbacks)
	cms.Patch("/feedbacks/:id/status", h.UpdateCMSFeedbackStatus)

	// Facilities extended
	api.Patch("/facilities/tickets/:id/status", requireAuth, sharedmw.RequirePermission("facilities.manage"), h.UpdateFacilityTicketStatus)

	// Library extended (mutasi khusus LIBRARIAN / ADMIN)
	lib := api.Group("/library", requireAuth, sharedmw.RequirePermission("library.manage"))
	lib.Post("/books", h.CreateLibraryBook)
	lib.Post("/loans", h.CreateLibraryLoan)
	lib.Patch("/loans/:id/return", h.ReturnLibraryLoan)

	// Private file upload ke Cloudflare R2
	api.Post("/files/upload", requireAuth, h.UploadFile)
}

func (h *Handler) invalidatePublicCache(ctx context.Context) {
	inv, ok := h.cache.(domain.CacheInvalidator)
	if !ok || inv == nil {
		return
	}
	for _, key := range []string{publicHomeCacheKey, publicArticlesCacheKey, publicAnnouncementsCacheKey} {
		if err := inv.DeleteKey(ctx, key); err != nil {
			slog.Warn("gagal menghapus cache publik CMS", slog.String("key", key), slog.Any("error", err))
		}
	}
}

func (h *Handler) ListPublicArticles(c *fiber.Ctx) error {
	p := parsePagination(c)
	category := strings.ToUpper(strings.TrimSpace(c.Query("category")))

	if category == "" && p.Page == 1 && h.cache != nil {
		if raw, found, err := h.cache.GetBytes(c.UserContext(), publicArticlesCacheKey); err == nil && found {
			var cached struct {
				Items []domain.ArticleSummary `json:"items"`
				Meta  domain.Pagination       `json:"meta"`
			}
			if json.Unmarshal(raw, &cached) == nil {
				return writeOKWithMeta(c, cached.Items, cached.Meta)
			}
		}
	}

	items, total, err := h.extRepo.ListPublicArticles(c.UserContext(), category, p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ARTICLE_LIST_ERROR", "Gagal memuat daftar berita.")
	}
	p.Total = total

	if category == "" && p.Page == 1 && h.cache != nil {
		if encoded, err := json.Marshal(fiber.Map{"items": items, "meta": p}); err == nil {
			if setErr := h.cache.SetBytes(c.UserContext(), publicArticlesCacheKey, encoded, publicHomeCacheTTL); setErr != nil {
				slog.Warn("gagal menyimpan cache artikel publik", slog.Any("error", setErr))
			}
		}
	}
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) GetPublicArticleBySlug(c *fiber.Ctx) error {
	item, err := h.extRepo.GetArticleBySlug(c.UserContext(), c.Params("slug"))
	if err != nil {
		return writeError(c, fiber.StatusNotFound, "ARTICLE_NOT_FOUND", "Artikel tidak ditemukan.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": item})
}

func (h *Handler) ListPublicAnnouncements(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.extRepo.ListPublicAnnouncements(c.UserContext(), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ANNOUNCEMENT_LIST_ERROR", "Gagal memuat pengumuman publik.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) GetPublicPPDB(c *fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data": fiber.Map{
			"title":  "Informasi PPDB SMP Negeri 29 Jakarta",
			"status": "INFO",
			"url":    "https://ppdb.jakarta.go.id",
		},
	})
}

func (h *Handler) VerifyLetterQR(c *fiber.Ctx) error {
	ver, err := h.extRepo.VerifyLetterByQRToken(c.UserContext(), strings.TrimSpace(c.Params("qrToken")))
	if err != nil {
		return writeError(c, fiber.StatusNotFound, "LETTER_QR_INVALID", "Dokumen surat tidak ditemukan atau kode QR tidak valid.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": ver})
}

func (h *Handler) CreateCMSArticle(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var input domain.CreateArticleInput
	if err := c.BodyParser(&input); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data artikel tidak valid.")
	}
	if strings.TrimSpace(input.Slug) == "" || strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.Content) == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Slug, judul, dan konten artikel wajib diisi.")
	}
	if input.Category == "" {
		input.Category = "NEWS"
	}
	if input.Status == "" {
		input.Status = "DRAFT"
	}
	created, err := h.extRepo.CreateArticle(c.UserContext(), p.ID, input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ARTICLE_CREATE_ERROR", "Gagal menyimpan artikel.")
	}
	h.invalidatePublicCache(c.UserContext())
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) DeleteCMSArticle(c *fiber.Ctx) error {
	if err := h.extRepo.DeleteArticle(c.UserContext(), c.Params("id")); err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ARTICLE_DELETE_ERROR", "Gagal menghapus artikel.")
	}
	h.invalidatePublicCache(c.UserContext())
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"deleted": true}})
}

func (h *Handler) CreateCMSBanner(c *fiber.Ctx) error {
	var input domain.CreateBannerInput
	if err := c.BodyParser(&input); err != nil || strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.ImageKey) == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Judul dan imageKey banner wajib diisi.")
	}
	created, err := h.extRepo.CreateBanner(c.UserContext(), input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "BANNER_CREATE_ERROR", "Gagal menyimpan hero banner.")
	}
	h.invalidatePublicCache(c.UserContext())
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) DeleteCMSBanner(c *fiber.Ctx) error {
	if err := h.extRepo.DeleteBanner(c.UserContext(), c.Params("id")); err != nil {
		return writeError(c, fiber.StatusInternalServerError, "BANNER_DELETE_ERROR", "Gagal menghapus hero banner.")
	}
	h.invalidatePublicCache(c.UserContext())
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"deleted": true}})
}

func (h *Handler) CreateCMSAnnouncement(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var input domain.CreateAnnouncementInput
	if err := c.BodyParser(&input); err != nil || strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.Content) == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Judul dan konten pengumuman wajib diisi.")
	}
	if input.TargetAudience == "" {
		input.TargetAudience = "ALL"
	}
	created, err := h.extRepo.CreateAnnouncement(c.UserContext(), p.ID, input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ANNOUNCEMENT_CREATE_ERROR", "Gagal menyimpan pengumuman.")
	}
	h.invalidatePublicCache(c.UserContext())
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) DeleteCMSAnnouncement(c *fiber.Ctx) error {
	if err := h.extRepo.DeleteAnnouncement(c.UserContext(), c.Params("id")); err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ANNOUNCEMENT_DELETE_ERROR", "Gagal menghapus pengumuman.")
	}
	h.invalidatePublicCache(c.UserContext())
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"deleted": true}})
}

func (h *Handler) ListCMSAlumni(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.extRepo.ListAlumni(c.UserContext(), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ALUMNI_LIST_ERROR", "Gagal memuat data alumni.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) CreateCMSAlumni(c *fiber.Ctx) error {
	var rec domain.AlumniRecord
	if err := c.BodyParser(&rec); err != nil || strings.TrimSpace(rec.FullName) == "" || rec.GraduationYear <= 0 {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Nama lengkap dan tahun lulus alumni wajib diisi.")
	}
	created, err := h.extRepo.CreateAlumni(c.UserContext(), rec)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ALUMNI_CREATE_ERROR", "Gagal menyimpan data alumni.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) ListCMSFeedbacks(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.extRepo.ListFeedbacks(c.UserContext(), strings.ToUpper(strings.TrimSpace(c.Query("status"))), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "FEEDBACK_LIST_ERROR", "Gagal memuat pengaduan publik.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) UpdateCMSFeedbackStatus(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var body struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := c.BodyParser(&body); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format moderasi pengaduan tidak valid.")
	}
	status := strings.ToUpper(strings.TrimSpace(body.Status))
	if status == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Status pengaduan wajib diisi.")
	}
	if err := h.extRepo.UpdateFeedbackStatus(c.UserContext(), c.Params("id"), p.ID, status, body.Note); err != nil {
		return writeError(c, fiber.StatusInternalServerError, "FEEDBACK_UPDATE_ERROR", "Gagal memperbarui status pengaduan.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"id": c.Params("id"), "status": status}})
}

func (h *Handler) UpdateFacilityTicketStatus(c *fiber.Ctx) error {
	var body struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format status tiket tidak valid.")
	}
	status := strings.ToUpper(strings.TrimSpace(body.Status))
	if err := h.extRepo.UpdateTicketStatus(c.UserContext(), c.Params("id"), status); err != nil {
		return writeError(c, fiber.StatusInternalServerError, "TICKET_UPDATE_ERROR", "Gagal memperbarui status tiket.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"id": c.Params("id"), "status": status}})
}

func (h *Handler) CreateLibraryBook(c *fiber.Ctx) error {
	var input domain.CreateBookInput
	if err := c.BodyParser(&input); err != nil || strings.TrimSpace(input.Title) == "" || input.TotalCopies < 1 {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Judul dan jumlah eksemplar buku wajib diisi.")
	}
	created, err := h.extRepo.CreateBook(c.UserContext(), input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "BOOK_CREATE_ERROR", "Gagal menambahkan buku ke katalog.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) CreateLibraryLoan(c *fiber.Ctx) error {
	p, _ := sharedmw.CurrentPrincipal(c)
	var input domain.CreateLoanInput
	if err := c.BodyParser(&input); err != nil || input.BookID == "" || input.BorrowerUserID == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "bookId dan borrowerUserId wajib diisi.")
	}
	if input.DueAt.IsZero() {
		input.DueAt = time.Now().Add(7 * 24 * time.Hour)
	}
	created, err := h.extRepo.CreateLoan(c.UserContext(), p.ID, input)
	if err != nil {
		return writeError(c, fiber.StatusConflict, "LOAN_CREATE_ERROR", "Gagal memproses peminjaman buku (stok mungkin habis).")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *Handler) ReturnLibraryLoan(c *fiber.Ctx) error {
	returned, err := h.extRepo.ReturnLoan(c.UserContext(), c.Params("id"))
	if err != nil {
		return writeError(c, fiber.StatusNotFound, "LOAN_RETURN_ERROR", "Transaksi peminjaman tidak ditemukan atau sudah dikembalikan.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": returned})
}

func (h *Handler) UploadFile(c *fiber.Ctx) error {
	if h.storage == nil {
		return writeError(c, fiber.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Layanan penyimpanan dokumen R2 belum dikonfigurasi.")
	}
	fileHeader, err := c.FormFile("file")
	if err != nil {
		return writeError(c, fiber.StatusBadRequest, "FILE_REQUIRED", "File wajib diunggah melalui field 'file'.")
	}
	if fileHeader.Size > maxUploadBytes {
		return writeError(c, fiber.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Ukuran file maksimal 10 MB.")
	}
	declaredType := strings.ToLower(strings.TrimSpace(fileHeader.Header.Get("Content-Type")))
	if _, ok := allowedUploadMIMEs[declaredType]; !ok {
		return writeError(c, fiber.StatusBadRequest, "INVALID_MIME_TYPE", "Tipe file harus PDF, JPEG, PNG, atau WebP.")
	}

	f, err := fileHeader.Open()
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "FILE_OPEN_ERROR", "Gagal membaca file yang diunggah.")
	}
	defer func() {
		_ = f.Close()
	}()

	// Magic-byte sniffing (OWASP A04/A08): verifikasi isi file sebenarnya, bukan hanya header klien.
	head := make([]byte, 512)
	n, readErr := f.Read(head)
	if readErr != nil && readErr != io.EOF {
		return writeError(c, fiber.StatusInternalServerError, "FILE_READ_ERROR", "Gagal memverifikasi isi file.")
	}
	sniffedType := http.DetectContentType(head[:n])
	safeExt, ok := allowedUploadMIMEs[sniffedType]
	if !ok {
		return writeError(c, fiber.StatusBadRequest, "INVALID_FILE_CONTENT", "Isi file tidak sesuai dengan format PDF, JPEG, PNG, atau WebP yang diizinkan.")
	}

	// Prefix "finance/" mengarahkan dokumen keuangan/SPJ ke penyimpanan lokal privat (localfs)
	// pada mode STORAGE_DRIVER=hybrid; dokumen lainnya disimpan di Cloudflare R2.
	prefix := "private"
	switch strings.ToLower(strings.TrimSpace(c.FormValue("category"))) {
	case "finance", "finance_receipt", "finance_spj", "spj":
		prefix = "finance"
	}
	objectKey := fmt.Sprintf("%s/%s/%s%s", prefix, time.Now().Format("2006/01"), uuid.NewString(), safeExt)
	reader := io.MultiReader(bytes.NewReader(head[:n]), f)
	if err := h.storage.PutObject(c.UserContext(), objectKey, sniffedType, reader, fileHeader.Size); err != nil {
		return writeError(c, fiber.StatusBadGateway, "STORAGE_UPLOAD_ERROR", "Gagal mengunggah dokumen ke storage.")
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"data": fiber.Map{
			"objectKey": objectKey,
			"mimeType":  sniffedType,
			"fileSize":  fileHeader.Size,
		},
	})
}
