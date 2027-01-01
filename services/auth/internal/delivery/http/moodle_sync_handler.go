package http

import (
	"crypto/subtle"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

// MoodleSyncHandler menyediakan data akses pengguna & kelas dari Go untuk Moodle LMS/CBT.
type MoodleSyncHandler struct {
	repo      domain.MoodleSyncRepository
	syncToken string
}

// NewMoodleSyncHandler membuat instance MoodleSyncHandler baru.
func NewMoodleSyncHandler(repo domain.MoodleSyncRepository, syncToken string) *MoodleSyncHandler {
	return &MoodleSyncHandler{
		repo:      repo,
		syncToken: strings.TrimSpace(syncToken),
	}
}

// RegisterRoutes memasang endpoint /api/v1/auth/moodle/* yang dilindungi Authorization: Bearer <MOODLE_SYNC_TOKEN>.
func (h *MoodleSyncHandler) RegisterRoutes(app *fiber.App) {
	group := app.Group("/api/v1/auth/moodle", h.requireServiceBearer())
	group.Get("/users", h.ListUsers)
	group.Get("/users/:identifier", h.GetUser)
}

func (h *MoodleSyncHandler) requireServiceBearer() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if h.syncToken == "" {
			return writeError(c, fiber.StatusServiceUnavailable, "MOODLE_SYNC_DISABLED", "MOODLE_SYNC_TOKEN belum dikonfigurasi.")
		}
		authHeader := strings.TrimSpace(c.Get("Authorization"))
		if len(authHeader) <= 7 || !strings.EqualFold(authHeader[:7], "bearer ") {
			return writeError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Header Authorization: Bearer <token> wajib disertakan.")
		}
		provided := strings.TrimSpace(authHeader[7:])
		if subtle.ConstantTimeCompare([]byte(provided), []byte(h.syncToken)) != 1 {
			return writeError(c, fiber.StatusUnauthorized, "INVALID_SERVICE_TOKEN", "Token layanan Moodle tidak valid.")
		}
		return c.Next()
	}
}

// GetUser mengembalikan profil pengguna, role Moodle, NIS/NISN/NIP, dan kelas/cohort Go.
func (h *MoodleSyncHandler) GetUser(c *fiber.Ctx) error {
	identifier := strings.TrimSpace(c.Params("identifier"))
	if identifier == "" {
		return writeError(c, fiber.StatusBadRequest, "INVALID_IDENTIFIER", "Identifier pengguna (username/email/sso_sub) wajib diisi.")
	}
	profile, err := h.repo.GetMoodleUserByIdentifier(c.UserContext(), identifier)
	if err != nil {
		return writeError(c, fiber.StatusNotFound, "USER_NOT_FOUND", "Pengguna tidak ditemukan.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": profile})
}

// ListUsers mengembalikan daftar pengguna + kelas/cohort terpaginasi untuk sinkronisasi Moodle LMS/CBT.
func (h *MoodleSyncHandler) ListUsers(c *fiber.Ctx) error {
	pg := parsePagination(c)
	classID := strings.TrimSpace(c.Query("classId"))
	roleCode := strings.ToUpper(strings.TrimSpace(c.Query("role")))

	items, total, err := h.repo.ListMoodleUsers(c.UserContext(), classID, roleCode, pg)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "MOODLE_USERS_ERROR", "Gagal memuat daftar pengguna untuk Moodle.")
	}
	pg.Total = total
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": items, "meta": pg})
}
