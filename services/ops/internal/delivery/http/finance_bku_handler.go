package http

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

// FinanceBKURepository mendefinisikan operasi DB BKU & pengajuan/pencairan dana.
type FinanceBKURepository interface {
	ListCashTransactions(ctx context.Context, fiscalYear, month int, fundSource, txType string, p domain.Pagination) ([]opspg.CashTransaction, int, error)
	CreateCashTransaction(ctx context.Context, recordedBy string, in opspg.CashTransaction) (opspg.CashTransaction, error)
	UpdateCashTransaction(ctx context.Context, id string, in opspg.CashTransaction) error
	DeleteCashTransaction(ctx context.Context, id string) error
	ListDisbursementRequests(ctx context.Context, actorID string, canViewAll bool, status string) ([]opspg.DisbursementRequest, error)
	CreateDisbursementRequest(ctx context.Context, requesterID string, in opspg.DisbursementRequest) (opspg.DisbursementRequest, error)
	ApproveDisbursementRequest(ctx context.Context, id, approverID, status string) error
	DisburseRequest(ctx context.Context, id, treasurerID string) (opspg.CashTransaction, error)
}

// RegisterFinanceBKURoutes mendaftarkan endpoint BKU & pengajuan pencairan dana di grup /api/v1/finance.
func RegisterFinanceBKURoutes(app *fiber.App, requireAuth fiber.Handler, repo FinanceBKURepository) {
	fin := app.Group("/api/v1/finance", requireAuth)

	// --- Buku Kas Umum (BKU) ---
	fin.Get("/transactions", requireFinanceRead(), func(c *fiber.Ctx) error {
		fiscalYear, _ := strconv.Atoi(strings.TrimSpace(c.Query("fiscalYear")))
		month, _ := strconv.Atoi(strings.TrimSpace(c.Query("month")))
		p := parsePagination(c)
		items, total, err := repo.ListCashTransactions(c.UserContext(), fiscalYear, month, c.Query("fundSource"), c.Query("transactionType"), p)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TRANSACTION_LIST_ERROR", "Gagal memuat transaksi BKU.")
		}
		p.Total = total
		return response.OKWithMeta(c, items, p)
	})

	fin.Post("/transactions", sharedmw.RequirePermission("finance.manage"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var in opspg.CashTransaction
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data transaksi BKU tidak valid.")
		}
		in.TransactionDate = strings.TrimSpace(in.TransactionDate)
		if in.TransactionDate == "" {
			in.TransactionDate = time.Now().Format("2006-01-02")
		}
		in.TransactionType = strings.ToUpper(strings.TrimSpace(in.TransactionType))
		in.FundSource = strings.ToUpper(strings.TrimSpace(in.FundSource))
		in.Description = strings.TrimSpace(in.Description)
		if (in.TransactionType != "INCOME" && in.TransactionType != "EXPENSE") || !validFundSources[in.FundSource] || in.Amount <= 0 || in.Description == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "transactionType (INCOME/EXPENSE), fundSource, amount > 0, dan description wajib valid.")
		}
		created, err := repo.CreateCashTransaction(c.UserContext(), p.ID, in)
		if err != nil {
			switch {
			case errors.Is(err, opspg.ErrBudgetExceeded):
				return response.Error(c, fiber.StatusConflict, "BUDGET_EXCEEDED", "Pengeluaran melebihi sisa pagu anggaran RKAS.")
			case errors.Is(err, opspg.ErrBudgetNotFound):
				return response.Error(c, fiber.StatusNotFound, "BUDGET_NOT_FOUND", "Pos anggaran RKAS tidak ditemukan.")
			default:
				return response.Error(c, fiber.StatusInternalServerError, "TRANSACTION_CREATE_ERROR", "Gagal menyimpan transaksi BKU.")
			}
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	fin.Patch("/transactions/:id", sharedmw.RequirePermission("finance.manage"), func(c *fiber.Ctx) error {
		var in opspg.CashTransaction
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format pembaruan transaksi tidak valid.")
		}
		if err := repo.UpdateCashTransaction(c.UserContext(), c.Params("id"), in); err != nil {
			if errors.Is(err, opspg.ErrTransactionNotFound) {
				return response.Error(c, fiber.StatusNotFound, "TRANSACTION_NOT_FOUND", "Transaksi BKU tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "TRANSACTION_UPDATE_ERROR", "Gagal memperbarui transaksi BKU.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	fin.Delete("/transactions/:id", sharedmw.RequirePermission("finance.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteCashTransaction(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, opspg.ErrTransactionNotFound) {
				return response.Error(c, fiber.StatusNotFound, "TRANSACTION_NOT_FOUND", "Transaksi BKU tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "TRANSACTION_DELETE_ERROR", "Gagal menghapus transaksi BKU.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	// --- Pengajuan & Pencairan Dana ---
	fin.Get("/disbursements", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		canViewAll := p.HasPermission("finance.read") || p.HasPermission("finance.manage") || p.HasPermission("approvals.manage") || p.HasPermission("*")
		items, err := repo.ListDisbursementRequests(c.UserContext(), p.ID, canViewAll, c.Query("status"))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "DISBURSEMENT_LIST_ERROR", "Gagal memuat daftar pengajuan dana.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	fin.Post("/disbursements", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var in opspg.DisbursementRequest
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format pengajuan dana tidak valid.")
		}
		in.BudgetPlanID = strings.TrimSpace(in.BudgetPlanID)
		in.Title = strings.TrimSpace(in.Title)
		in.Purpose = strings.TrimSpace(in.Purpose)
		if in.BudgetPlanID == "" || in.Title == "" || in.Purpose == "" || in.Amount <= 0 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "budgetPlanId, title, purpose, dan amount > 0 wajib diisi.")
		}
		created, err := repo.CreateDisbursementRequest(c.UserContext(), p.ID, in)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "DISBURSEMENT_CREATE_ERROR", "Gagal menyimpan pengajuan dana.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	fin.Patch("/disbursements/:id/approve", sharedmw.RequirePermission("approvals.manage"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			Status string `json:"status"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format persetujuan tidak valid.")
		}
		status := strings.ToUpper(strings.TrimSpace(body.Status))
		if status != "APPROVED" && status != "REJECTED" {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "status harus APPROVED atau REJECTED.")
		}
		if err := repo.ApproveDisbursementRequest(c.UserContext(), c.Params("id"), p.ID, status); err != nil {
			if errors.Is(err, opspg.ErrDisbursementNotFound) {
				return response.Error(c, fiber.StatusNotFound, "DISBURSEMENT_NOT_FOUND", "Pengajuan dana PENDING tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "DISBURSEMENT_APPROVE_ERROR", "Gagal memproses persetujuan pengajuan dana.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "status": status})
	})

	fin.Patch("/disbursements/:id/disburse", sharedmw.RequirePermission("finance.manage"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		txRec, err := repo.DisburseRequest(c.UserContext(), c.Params("id"), p.ID)
		if err != nil {
			switch {
			case errors.Is(err, opspg.ErrDisbursementNotFound):
				return response.Error(c, fiber.StatusNotFound, "DISBURSEMENT_NOT_FOUND", "Pengajuan dana tidak ditemukan.")
			case errors.Is(err, opspg.ErrDisbursementNotApproved):
				return response.Error(c, fiber.StatusConflict, "DISBURSEMENT_NOT_APPROVED", "Hanya pengajuan berstatus APPROVED yang dapat dicairkan.")
			case errors.Is(err, opspg.ErrBudgetExceeded):
				return response.Error(c, fiber.StatusConflict, "BUDGET_EXCEEDED", "Pencairan melebihi sisa pagu anggaran RKAS.")
			default:
				return response.Error(c, fiber.StatusInternalServerError, "DISBURSE_ERROR", "Gagal mencairkan dana.")
			}
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "status": "DISBURSED", "transaction": txRec})
	})
}
