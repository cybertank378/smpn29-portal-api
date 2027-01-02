package http

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

var validIncomingUrgencies = map[string]bool{
	"NORMAL":       true,
	"URGENT":       true,
	"CONFIDENTIAL": true,
}

var validIncomingStatuses = map[string]bool{
	"RECEIVED": true,
	"DISPOSED": true,
	"ARCHIVED": true,
}

var validDispositionStatuses = map[string]bool{
	"PENDING":     true,
	"IN_PROGRESS": true,
	"COMPLETED":   true,
}

// IncomingLettersRepository mendefinisikan operasi DB surat masuk & disposisi.
type IncomingLettersRepository interface {
	ListIncomingLetters(ctx context.Context, status, urgency, search string, p domain.Pagination) ([]opspg.IncomingLetter, int, error)
	CreateIncomingLetter(ctx context.Context, recordedBy string, in opspg.IncomingLetter) (opspg.IncomingLetter, error)
	UpdateIncomingLetter(ctx context.Context, id string, in opspg.IncomingLetter) error
	DeleteIncomingLetter(ctx context.Context, id string) error
	ListLetterDispositions(ctx context.Context, incomingLetterID string) ([]opspg.LetterDisposition, error)
	CreateLetterDisposition(ctx context.Context, fromUserID, incomingLetterID string, in opspg.LetterDisposition) (opspg.LetterDisposition, error)
	UpdateDispositionStatus(ctx context.Context, id, actorUserID string, bypassScope bool, status string) error
}

func requireDispositionCreate() fiber.Handler {
	return func(c *fiber.Ctx) error {
		p, ok := sharedmw.CurrentPrincipal(c)
		if !ok {
			return response.Error(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.")
		}
		if p.HasPermission("approvals.manage") || p.HasPermission("letters.manage") || p.HasPermission("*") {
			return c.Next()
		}
		return response.Error(c, fiber.StatusForbidden, "FORBIDDEN", "Memerlukan izin approvals.manage atau letters.manage.")
	}
}

// RegisterIncomingLettersRoutes mendaftarkan endpoint buku agenda surat masuk & disposisi.
func RegisterIncomingLettersRoutes(app *fiber.App, requireAuth fiber.Handler, repo IncomingLettersRepository) {
	admin := app.Group("/api/v1/administration", requireAuth)

	admin.Get("/incoming-letters", sharedmw.RequirePermission("letters.manage"), func(c *fiber.Ctx) error {
		p := parsePagination(c)
		items, total, err := repo.ListIncomingLetters(
			c.UserContext(),
			c.Query("status"),
			c.Query("urgency"),
			c.Query("search"),
			p,
		)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "INCOMING_LETTER_LIST_ERROR", "Gagal memuat daftar surat masuk.")
		}
		p.Total = total
		return response.OKWithMeta(c, items, p)
	})

	admin.Post("/incoming-letters", sharedmw.RequirePermission("letters.manage"), func(c *fiber.Ctx) error {
		principal, _ := sharedmw.CurrentPrincipal(c)
		var in opspg.IncomingLetter
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data surat masuk tidak valid.")
		}
		in.AgendaNumber = strings.TrimSpace(in.AgendaNumber)
		in.LetterNumber = strings.TrimSpace(in.LetterNumber)
		in.Sender = strings.TrimSpace(in.Sender)
		in.Subject = strings.TrimSpace(in.Subject)
		in.ReceivedDate = strings.TrimSpace(in.ReceivedDate)
		if in.ReceivedDate == "" {
			in.ReceivedDate = time.Now().Format("2006-01-02")
		}
		in.Urgency = strings.ToUpper(strings.TrimSpace(in.Urgency))
		if in.Urgency == "" {
			in.Urgency = "NORMAL"
		}
		if in.AgendaNumber == "" || in.LetterNumber == "" || in.Sender == "" || in.Subject == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "agendaNumber, letterNumber, sender, dan subject wajib diisi.")
		}
		if !validIncomingUrgencies[in.Urgency] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_URGENCY", "urgency harus NORMAL, URGENT, atau CONFIDENTIAL.")
		}
		created, err := repo.CreateIncomingLetter(c.UserContext(), principal.ID, in)
		if err != nil {
			if errors.Is(err, opspg.ErrIncomingLetterDuplicate) {
				return response.Error(c, fiber.StatusConflict, "AGENDA_NUMBER_DUPLICATE", "Nomor agenda surat masuk sudah terdaftar.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "INCOMING_LETTER_CREATE_ERROR", "Gagal menyimpan surat masuk.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	admin.Patch("/incoming-letters/:id", sharedmw.RequirePermission("letters.manage"), func(c *fiber.Ctx) error {
		var in opspg.IncomingLetter
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format pembaruan surat masuk tidak valid.")
		}
		in.Urgency = strings.ToUpper(strings.TrimSpace(in.Urgency))
		in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
		if in.Urgency != "" && !validIncomingUrgencies[in.Urgency] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_URGENCY", "urgency harus NORMAL, URGENT, atau CONFIDENTIAL.")
		}
		if in.Status != "" && !validIncomingStatuses[in.Status] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "status harus RECEIVED, DISPOSED, atau ARCHIVED.")
		}
		if err := repo.UpdateIncomingLetter(c.UserContext(), c.Params("id"), in); err != nil {
			if errors.Is(err, opspg.ErrIncomingLetterNotFound) {
				return response.Error(c, fiber.StatusNotFound, "INCOMING_LETTER_NOT_FOUND", "Surat masuk tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "INCOMING_LETTER_UPDATE_ERROR", "Gagal memperbarui surat masuk.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	admin.Delete("/incoming-letters/:id", sharedmw.RequirePermission("letters.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteIncomingLetter(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, opspg.ErrIncomingLetterNotFound) {
				return response.Error(c, fiber.StatusNotFound, "INCOMING_LETTER_NOT_FOUND", "Surat masuk tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "INCOMING_LETTER_DELETE_ERROR", "Gagal menghapus surat masuk.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	admin.Get("/incoming-letters/:id/dispositions", func(c *fiber.Ctx) error {
		items, err := repo.ListLetterDispositions(c.UserContext(), c.Params("id"))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "DISPOSITION_LIST_ERROR", "Gagal memuat riwayat disposisi.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	admin.Post("/incoming-letters/:id/dispositions", requireDispositionCreate(), func(c *fiber.Ctx) error {
		principal, _ := sharedmw.CurrentPrincipal(c)
		var in opspg.LetterDisposition
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data disposisi tidak valid.")
		}
		in.ToUserID = strings.TrimSpace(in.ToUserID)
		in.Instruction = strings.TrimSpace(in.Instruction)
		if in.ToUserID == "" || in.Instruction == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "toUserId dan instruction wajib diisi.")
		}
		created, err := repo.CreateLetterDisposition(c.UserContext(), principal.ID, c.Params("id"), in)
		if err != nil {
			if errors.Is(err, opspg.ErrIncomingLetterNotFound) {
				return response.Error(c, fiber.StatusNotFound, "INCOMING_LETTER_NOT_FOUND", "Surat masuk tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "DISPOSITION_CREATE_ERROR", "Gagal membuat disposisi surat.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	admin.Patch("/dispositions/:id/status", func(c *fiber.Ctx) error {
		principal, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			Status string `json:"status"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format status disposisi tidak valid.")
		}
		status := strings.ToUpper(strings.TrimSpace(body.Status))
		if !validDispositionStatuses[status] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "status harus PENDING, IN_PROGRESS, atau COMPLETED.")
		}
		bypass := principal.HasPermission("letters.manage") || principal.HasPermission("*")
		if err := repo.UpdateDispositionStatus(c.UserContext(), c.Params("id"), principal.ID, bypass, status); err != nil {
			switch {
			case errors.Is(err, opspg.ErrDispositionNotFound):
				return response.Error(c, fiber.StatusNotFound, "DISPOSITION_NOT_FOUND", "Disposisi tidak ditemukan.")
			case errors.Is(err, opspg.ErrDispositionForbidden):
				return response.Error(c, fiber.StatusForbidden, "FORBIDDEN", "Hanya penerima disposisi atau TU yang dapat memperbarui status ini.")
			default:
				return response.Error(c, fiber.StatusInternalServerError, "DISPOSITION_UPDATE_ERROR", "Gagal memperbarui status disposisi.")
			}
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "status": status, "updated": true})
	})
}
