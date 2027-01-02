package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

const (
	publicHomeCacheKey    = "ops:cms:public:home"
	publicHomeCacheTTL    = 120 * time.Second
	feedbackRateLimitMax  = 5
	feedbackRateLimitWin  = 10 * time.Minute
	feedbackRateKeyPrefix = "ops:rl:feedback:"
)

// Handler menangani seluruh endpoint HTTP untuk microservice ops-service.
type Handler struct {
	repo    domain.OpsRepository
	extRepo domain.OpsExtendedRepository
	cache   domain.CacheStore
	storage domain.ObjectStorage
}

// NewHandler membuat instance Handler baru.
func NewHandler(repo domain.OpsRepository, cache domain.CacheStore, storage domain.ObjectStorage) *Handler {
	return &Handler{repo: repo, cache: cache, storage: storage}
}

// RegisterRoutes mendaftarkan route public CMS, administration, facilities, library, files, dan health.
func (h *Handler) RegisterRoutes(app *fiber.App, requireAuth fiber.Handler, healthFn fiber.Handler) {
	app.Get("/health", healthFn)

	api := app.Group("/api/v1")

	// CMS Publik (tanpa auth)
	pub := api.Group("/public")
	pub.Get("/home", h.GetPublicHome)
	pub.Post("/feedback", h.CreateFeedback)

	// Administration (Tata Usaha: SIS, GTK, E-Persuratan QR)
	admin := api.Group("/administration", requireAuth)
	admin.Get("/students", sharedmw.RequirePermission("students.manage"), h.ListStudents)
	admin.Get("/staff", sharedmw.RequirePermission("staff.manage"), h.ListStaff)
	admin.Get("/letters", sharedmw.RequirePermission("letters.manage"), h.ListLetters)
	admin.Post("/letters", sharedmw.RequirePermission("letters.manage"), h.CreateLetter)

	// Facilities (Sarpras: aset, tiket kerusakan, booking ruang)
	fac := api.Group("/facilities", requireAuth)
	fac.Get("/assets", h.ListAssets)
	fac.Get("/tickets", h.ListFacilityTickets)
	fac.Post("/tickets", h.CreateFacilityTicket)
	fac.Get("/bookings", h.ListRoomBookings)
	fac.Post("/bookings", h.CreateRoomBooking)

	// Library (Perpustakaan)
	lib := api.Group("/library", requireAuth)
	lib.Get("/books", h.ListLibraryBooks)
	lib.Get("/loans", h.ListLibraryLoans)

	// Parent (Orang Tua: sirkulasi perpustakaan anak tertaut)
	parent := api.Group("/parent", requireAuth)
	parent.Get("/children/:studentId/library-loans", h.ListChildLibraryLoans)

	// Student (Siswa: sirkulasi perpustakaan pribadi)
	student := api.Group("/student", requireAuth)
	student.Get("/library-loans", h.ListStudentLibraryLoans)

	// Private Files (Cloudflare R2 streaming dengan RBAC)
	api.Get("/files/:id", requireAuth, h.StreamFile)

	h.registerExtendedRoutes(api, requireAuth)
}

func (h *Handler) GetPublicHome(c *fiber.Ctx) error {
	if h.cache != nil {
		raw, found, err := h.cache.GetBytes(c.UserContext(), publicHomeCacheKey)
		if err != nil {
			slog.Warn("gagal membaca cache beranda ops-service", slog.Any("error", err))
		} else if found {
			var data domain.PublicHomeData
			if unmarshalErr := json.Unmarshal(raw, &data); unmarshalErr == nil {
				return writeOKWithMeta(c, data, fiber.Map{"cache": "hit"})
			}
		}
	}

	data, err := h.repo.GetPublicHome(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "CMS_HOME_ERROR", "Gagal memuat data beranda sekolah.")
	}

	if h.cache != nil {
		if encoded, marshalErr := json.Marshal(data); marshalErr != nil {
			slog.Warn("gagal marshal cache beranda ops-service", slog.Any("error", marshalErr))
		} else if setErr := h.cache.SetBytes(c.UserContext(), publicHomeCacheKey, encoded, publicHomeCacheTTL); setErr != nil {
			slog.Warn("gagal menyimpan cache beranda ops-service", slog.Any("error", setErr))
		}
	}

	return writeOKWithMeta(c, data, fiber.Map{"cache": "miss"})
}

func (h *Handler) CreateFeedback(c *fiber.Ctx) error {
	if h.cache != nil {
		allowed, err := h.cache.AllowRateLimit(c.UserContext(), feedbackRateKeyPrefix+c.IP(), feedbackRateLimitMax, feedbackRateLimitWin)
		if err == nil && !allowed {
			return writeError(c, fiber.StatusTooManyRequests, "RATE_LIMITED", "Batas pengiriman pengaduan tercapai. Silakan coba kembali beberapa saat lagi.")
		}
	}

	var input domain.PublicFeedbackInput
	if err := c.BodyParser(&input); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data pengaduan tidak valid.")
	}
	input.SenderName = strings.TrimSpace(input.SenderName)
	input.Subject = strings.TrimSpace(input.Subject)
	input.Message = strings.TrimSpace(input.Message)
	input.Category = strings.ToUpper(strings.TrimSpace(input.Category))
	if input.Category == "" {
		input.Category = "SUGGESTION"
	}
	if input.SenderName == "" || input.Subject == "" || input.Message == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Nama pengirim, subjek, dan pesan wajib diisi.")
	}
	if utf8.RuneCountInString(input.SenderName) > 120 || utf8.RuneCountInString(input.Subject) > 200 || utf8.RuneCountInString(input.Message) > 2000 {
		return writeError(c, fiber.StatusBadRequest, "INPUT_TOO_LONG", "Panjang input melebihi batas (nama maks 120, subjek maks 200, pesan maks 2000 karakter).")
	}
	if strings.ContainsRune(input.SenderName, '\x00') || strings.ContainsRune(input.Subject, '\x00') || strings.ContainsRune(input.Message, '\x00') {
		return writeError(c, fiber.StatusBadRequest, "INVALID_CHARACTER", "Input mengandung karakter kontrol yang tidak diizinkan.")
	}
	switch input.Category {
	case "SUGGESTION", "COMPLAINT", "QUESTION", "APPRECIATION":
	default:
		return writeError(c, fiber.StatusBadRequest, "INVALID_CATEGORY", "Kategori pengaduan tidak valid.")
	}

	rec, err := h.repo.CreateFeedback(c.UserContext(), input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "FEEDBACK_SAVE_ERROR", "Gagal menyimpan pengaduan publik.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": rec})
}

func (h *Handler) ListStudents(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.repo.ListStudents(c.UserContext(), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "SIS_LIST_ERROR", "Gagal memuat data induk siswa.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) ListStaff(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.repo.ListStaff(c.UserContext(), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "GTK_LIST_ERROR", "Gagal memuat data kepegawaian GTK.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) ListLetters(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.repo.ListLetters(c.UserContext(), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "LETTER_LIST_ERROR", "Gagal memuat daftar surat.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) CreateLetter(c *fiber.Ctx) error {
	principal, _ := sharedmw.CurrentPrincipal(c)
	var input domain.CreateLetterInput
	if err := c.BodyParser(&input); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data surat tidak valid.")
	}
	input.Category = strings.ToUpper(strings.TrimSpace(input.Category))
	input.Subject = strings.TrimSpace(input.Subject)
	if input.Category == "" || input.Subject == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Kategori dan perihal surat wajib diisi.")
	}
	rec, err := h.repo.CreateLetter(c.UserContext(), principal.ID, input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "LETTER_CREATE_ERROR", "Gagal membuat surat baru.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": rec})
}

func (h *Handler) ListAssets(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.repo.ListAssets(c.UserContext(), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ASSET_LIST_ERROR", "Gagal memuat inventaris aset.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) ListFacilityTickets(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.repo.ListFacilityTickets(c.UserContext(), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "TICKET_LIST_ERROR", "Gagal memuat tiket kerusakan.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) CreateFacilityTicket(c *fiber.Ctx) error {
	principal, _ := sharedmw.CurrentPrincipal(c)
	var input domain.CreateTicketInput
	if err := c.BodyParser(&input); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format tiket kerusakan tidak valid.")
	}
	input.Priority = strings.ToUpper(strings.TrimSpace(input.Priority))
	if input.Priority == "" {
		input.Priority = "MEDIUM"
	}
	if strings.TrimSpace(input.Location) == "" || strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.Description) == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Lokasi, judul, dan deskripsi tiket wajib diisi.")
	}
	rec, err := h.repo.CreateFacilityTicket(c.UserContext(), principal.ID, input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "TICKET_CREATE_ERROR", "Gagal membuat tiket kerusakan.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": rec})
}

func (h *Handler) ListRoomBookings(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.repo.ListRoomBookings(c.UserContext(), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "BOOKING_LIST_ERROR", "Gagal memuat daftar booking ruang.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) CreateRoomBooking(c *fiber.Ctx) error {
	principal, _ := sharedmw.CurrentPrincipal(c)
	var input domain.CreateBookingInput
	if err := c.BodyParser(&input); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format booking ruang tidak valid.")
	}
	if strings.TrimSpace(input.RoomName) == "" || strings.TrimSpace(input.Purpose) == "" || !input.EndAt.After(input.StartAt) {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Ruang, keperluan, dan rentang waktu valid wajib diisi.")
	}
	rec, err := h.repo.CreateRoomBooking(c.UserContext(), principal.ID, input)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "BOOKING_CREATE_ERROR", "Gagal menyimpan booking ruang.")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": rec})
}

func (h *Handler) ListLibraryBooks(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.repo.ListLibraryBooks(c.UserContext(), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "BOOK_LIST_ERROR", "Gagal memuat katalog buku.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) ListLibraryLoans(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.repo.ListLibraryLoans(c.UserContext(), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "LOAN_LIST_ERROR", "Gagal memuat peminjaman buku.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) ListChildLibraryLoans(c *fiber.Ctx) error {
	principal, ok := sharedmw.CurrentPrincipal(c)
	if !ok {
		return writeError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.")
	}
	parentRepo, ok := h.repo.(domain.ParentOpsRepository)
	if !ok {
		return writeError(c, fiber.StatusServiceUnavailable, "PARENT_REPO_UNAVAILABLE", "Layanan data perpustakaan anak belum tersedia.")
	}

	studentID := strings.TrimSpace(c.Params("studentId"))
	linked, err := parentRepo.IsParentOfStudent(c.UserContext(), principal.ID, studentID)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "PARENT_VERIFY_ERROR", "Gagal memverifikasi relasi orang tua dan anak.")
	}
	if !linked {
		return writeError(c, fiber.StatusForbidden, "FORBIDDEN_CHILD_ACCESS", "Anda tidak memiliki izin mengakses data anak ini.")
	}

	p := parsePagination(c)
	items, total, err := parentRepo.ListChildLibraryLoans(c.UserContext(), studentID, p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "CHILD_LOAN_LIST_ERROR", "Gagal memuat riwayat peminjaman buku anak.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) ListStudentLibraryLoans(c *fiber.Ctx) error {
	principal, ok := sharedmw.CurrentPrincipal(c)
	if !ok {
		return writeError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.")
	}
	studentRepo, ok := h.repo.(domain.StudentOpsRepository)
	if !ok {
		return writeError(c, fiber.StatusServiceUnavailable, "STUDENT_REPO_UNAVAILABLE", "Layanan data perpustakaan siswa belum tersedia.")
	}

	status := strings.ToUpper(strings.TrimSpace(c.Query("status")))
	if status != "" && status != "BORROWED" && status != "RETURNED" {
		return writeError(c, fiber.StatusBadRequest, "INVALID_STATUS", "Parameter status harus BORROWED atau RETURNED.")
	}

	p := parsePagination(c)
	items, total, err := studentRepo.ListStudentLibraryLoans(c.UserContext(), principal.ID, status, p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "STUDENT_LOAN_LIST_ERROR", "Gagal memuat riwayat peminjaman buku pribadi.")
	}
	p.Total = total
	return writeOKWithMeta(c, items, p)
}

func (h *Handler) StreamFile(c *fiber.Ctx) error {
	principal, ok := sharedmw.CurrentPrincipal(c)
	if !ok {
		return writeError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan untuk membuka dokumen.")
	}
	if h.storage == nil {
		return writeError(c, fiber.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Layanan penyimpanan dokumen R2 belum dikonfigurasi.")
	}

	meta, err := h.repo.FindFileMetadata(c.UserContext(), c.Params("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return writeError(c, fiber.StatusNotFound, "FILE_NOT_FOUND", "Dokumen tidak ditemukan.")
		}
		return writeError(c, fiber.StatusInternalServerError, "FILE_LOOKUP_ERROR", "Gagal memeriksa metadata dokumen.")
	}

	if !domain.CanReadFile(principal.ID, principal.Roles, principal.Permissions, principal.ScopeClassID, meta) {
		return writeError(c, fiber.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki izin untuk mengakses dokumen ini.")
	}

	obj, err := h.storage.GetObject(c.UserContext(), meta.ObjectKey)
	if err != nil {
		return writeError(c, fiber.StatusBadGateway, "STORAGE_READ_ERROR", "Gagal mengambil dokumen dari Cloudflare R2.")
	}

	contentType := meta.MimeType
	if contentType == "" {
		contentType = obj.ContentType
	}
	c.Set(fiber.HeaderContentType, contentType)
	if meta.FileName != "" {
		safeName := path.Base(meta.FileName)
		if disp := mime.FormatMediaType("inline", map[string]string{"filename": safeName}); disp != "" {
			c.Set(fiber.HeaderContentDisposition, disp)
		}
	}
	c.Set("Cache-Control", "private, no-store")
	return c.SendStream(obj.Body, int(obj.ContentLength))
}

func parsePagination(c *fiber.Ctx) domain.Pagination {
	page, err := strconv.Atoi(c.Query("page", "1"))
	if err != nil || page < 1 {
		page = 1
	}
	limit, err := strconv.Atoi(c.Query("limit", "20"))
	if err != nil || limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return domain.Pagination{Page: page, Limit: limit}
}

func writeOKWithMeta(c *fiber.Ctx, data any, meta any) error {
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    data,
		"meta":    meta,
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
