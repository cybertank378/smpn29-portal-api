package http

import (
	"context"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
)

var validSPJDocTypes = map[string]bool{
	"RECEIPT":     true,
	"TAX_INVOICE": true,
	"BAST":        true,
	"PHOTO":       true,
	"OTHER":       true,
}

// FinanceSPJRepository mendefinisikan operasi DB brankas dokumen SPJ lokal.
type FinanceSPJRepository interface {
	ListSPJDocuments(ctx context.Context, disbursementID string) ([]opspg.SPJDocument, error)
	CreateSPJDocument(ctx context.Context, disbursementID, actorID string, bypassScope bool, in opspg.SPJDocument) (opspg.SPJDocument, error)
	DeleteSPJDocument(ctx context.Context, docID, actorID string, bypassScope bool) error
	VerifyDisbursementSPJ(ctx context.Context, disbursementID string) error
}

// RegisterFinanceSPJRoutes mendaftarkan endpoint brankas SPJ lokal pada grup /api/v1/finance.
func RegisterFinanceSPJRoutes(app *fiber.App, requireAuth fiber.Handler, repo FinanceSPJRepository) {
	fin := app.Group("/api/v1/finance", requireAuth)

	fin.Get("/disbursements/:id/spj", func(c *fiber.Ctx) error {
		items, err := repo.ListSPJDocuments(c.UserContext(), c.Params("id"))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "SPJ_LIST_ERROR", "Gagal memuat daftar dokumen SPJ.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	fin.Post("/disbursements/:id/spj", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var in opspg.SPJDocument
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data dokumen SPJ tidak valid.")
		}
		in.DocType = strings.ToUpper(strings.TrimSpace(in.DocType))
		in.Title = strings.TrimSpace(in.Title)
		in.FileKey = strings.TrimSpace(in.FileKey)
		if !validSPJDocTypes[in.DocType] || in.Title == "" || in.FileKey == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "docType (RECEIPT/TAX_INVOICE/BAST/PHOTO/OTHER), title, dan fileKey wajib diisi.")
		}
		bypass := p.HasPermission("finance.manage") || p.HasPermission("*")
		created, err := repo.CreateSPJDocument(c.UserContext(), c.Params("id"), p.ID, bypass, in)
		if err != nil {
			switch {
			case errors.Is(err, opspg.ErrDisbursementNotFound):
				return response.Error(c, fiber.StatusNotFound, "DISBURSEMENT_NOT_FOUND", "Pengajuan dana tidak ditemukan.")
			case errors.Is(err, opspg.ErrSPJForbidden):
				return response.Error(c, fiber.StatusForbidden, "FORBIDDEN", "Hanya pengusul atau Bendahara yang dapat melampirkan SPJ.")
			default:
				return response.Error(c, fiber.StatusInternalServerError, "SPJ_CREATE_ERROR", "Gagal menyimpan dokumen SPJ.")
			}
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	fin.Delete("/spj/:docId", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		bypass := p.HasPermission("finance.manage") || p.HasPermission("*")
		if err := repo.DeleteSPJDocument(c.UserContext(), c.Params("docId"), p.ID, bypass); err != nil {
			switch {
			case errors.Is(err, opspg.ErrSPJNotFound):
				return response.Error(c, fiber.StatusNotFound, "SPJ_NOT_FOUND", "Dokumen SPJ tidak ditemukan.")
			case errors.Is(err, opspg.ErrSPJForbidden):
				return response.Error(c, fiber.StatusForbidden, "FORBIDDEN", "Hanya uploader atau Bendahara yang dapat menghapus dokumen SPJ.")
			case errors.Is(err, opspg.ErrSPJAlreadyVerified):
				return response.Error(c, fiber.StatusBadRequest, "SPJ_ALREADY_VERIFIED", "Dokumen SPJ tidak dapat dihapus setelah pengajuan diverifikasi.")
			default:
				return response.Error(c, fiber.StatusInternalServerError, "SPJ_DELETE_ERROR", "Gagal menghapus dokumen SPJ.")
			}
		}
		return response.OK(c, fiber.Map{"id": c.Params("docId"), "deleted": true})
	})

	fin.Patch("/disbursements/:id/verify-spj", sharedmw.RequirePermission("finance.manage"), func(c *fiber.Ctx) error {
		if err := repo.VerifyDisbursementSPJ(c.UserContext(), c.Params("id")); err != nil {
			switch {
			case errors.Is(err, opspg.ErrDisbursementNotFound):
				return response.Error(c, fiber.StatusNotFound, "DISBURSEMENT_NOT_FOUND", "Pengajuan dana tidak ditemukan.")
			case errors.Is(err, opspg.ErrDisbursementNotApproved):
				return response.Error(c, fiber.StatusConflict, "DISBURSEMENT_NOT_DISBURSED", "Hanya pengajuan berstatus DISBURSED yang dapat diverifikasi SPJ-nya.")
			case errors.Is(err, opspg.ErrSPJRequired):
				return response.Error(c, fiber.StatusBadRequest, "SPJ_REQUIRED", "Minimal harus ada 1 dokumen SPJ terlampir sebelum verifikasi.")
			default:
				return response.Error(c, fiber.StatusInternalServerError, "SPJ_VERIFY_ERROR", "Gagal memverifikasi SPJ pengajuan dana.")
			}
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "status": "SPJ_VERIFIED"})
	})
}
