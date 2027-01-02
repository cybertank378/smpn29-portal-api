package http

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
)

var validFundSources = map[string]bool{
	"BOS":       true,
	"BOP":       true,
	"COMMITTEE": true,
	"OTHER":     true,
}

var validBudgetStatuses = map[string]bool{
	"DRAFT":    true,
	"APPROVED": true,
	"CLOSED":   true,
}

// FinanceBudgetRepository mendefinisikan operasi DB pos anggaran RKAS.
type FinanceBudgetRepository interface {
	ListBudgetPlans(ctx context.Context, fiscalYear int, fundSource, status string) ([]opspg.BudgetPlan, error)
	BulkUpsertBudgetPlans(ctx context.Context, createdBy string, items []opspg.BudgetPlan) (int, int, []string)
	CreateBudgetPlan(ctx context.Context, createdBy string, in opspg.BudgetPlan) (opspg.BudgetPlan, error)
	UpdateBudgetPlan(ctx context.Context, id string, in opspg.BudgetPlan) error
	DeleteBudgetPlan(ctx context.Context, id string) error
}

func requireFinanceRead() fiber.Handler {
	return func(c *fiber.Ctx) error {
		p, ok := sharedmw.CurrentPrincipal(c)
		if !ok {
			return response.Error(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan.")
		}
		if p.HasPermission("finance.read") || p.HasPermission("finance.manage") || p.HasPermission("*") {
			return c.Next()
		}
		return response.Error(c, fiber.StatusForbidden, "FORBIDDEN", "Memerlukan izin finance.read atau finance.manage.")
	}
}

// RegisterFinanceRoutes mendaftarkan endpoint RKAS di grup /api/v1/finance.
func RegisterFinanceRoutes(app *fiber.App, requireAuth fiber.Handler, repo FinanceBudgetRepository) {
	fin := app.Group("/api/v1/finance", requireAuth)

	fin.Get("/budgets", requireFinanceRead(), func(c *fiber.Ctx) error {
		fiscalYear := 0
		if raw := strings.TrimSpace(c.Query("fiscalYear")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 2000 || v > 2100 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_FISCAL_YEAR", "Parameter fiscalYear tidak valid.")
			}
			fiscalYear = v
		}
		items, err := repo.ListBudgetPlans(c.UserContext(), fiscalYear, c.Query("fundSource"), c.Query("status"))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "BUDGET_LIST_ERROR", "Gagal memuat daftar pos anggaran RKAS.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	fin.Post("/budgets/import", sharedmw.RequirePermission("finance.manage"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			Items []opspg.BudgetPlan `json:"items"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data import RKAS tidak valid.")
		}
		if len(body.Items) == 0 || len(body.Items) > 1000 {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_BATCH_SIZE", "Jumlah baris import RKAS harus antara 1 hingga 1.000 baris.")
		}
		normalized := make([]opspg.BudgetPlan, 0, len(body.Items))
		for _, it := range body.Items {
			it.FundSource = strings.ToUpper(strings.TrimSpace(it.FundSource))
			it.AccountCode = strings.TrimSpace(it.AccountCode)
			it.ActivityName = strings.TrimSpace(it.ActivityName)
			if it.FiscalYear < 2000 || it.FiscalYear > 2100 || !validFundSources[it.FundSource] || it.AccountCode == "" || it.ActivityName == "" || it.AllocatedAmount <= 0 {
				return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Setiap baris wajib memiliki fiscalYear, fundSource, accountCode, activityName, dan allocatedAmount > 0.")
			}
			normalized = append(normalized, it)
		}
		inserted, failed, errs := repo.BulkUpsertBudgetPlans(c.UserContext(), p.ID, normalized)
		return response.OK(c, fiber.Map{"inserted": inserted, "failed": failed, "errors": errs})
	})

	fin.Post("/budgets", sharedmw.RequirePermission("finance.manage"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var in opspg.BudgetPlan
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data pos anggaran RKAS tidak valid.")
		}
		in.FundSource = strings.ToUpper(strings.TrimSpace(in.FundSource))
		in.AccountCode = strings.TrimSpace(in.AccountCode)
		in.ActivityName = strings.TrimSpace(in.ActivityName)
		in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
		if in.Status == "" {
			in.Status = "DRAFT"
		}
		if in.FiscalYear < 2000 || in.FiscalYear > 2100 || in.AccountCode == "" || in.ActivityName == "" || in.AllocatedAmount <= 0 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "fiscalYear, accountCode, activityName, dan allocatedAmount > 0 wajib diisi.")
		}
		if !validFundSources[in.FundSource] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_FUND_SOURCE", "fundSource harus BOS, BOP, COMMITTEE, atau OTHER.")
		}
		if !validBudgetStatuses[in.Status] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "status harus DRAFT, APPROVED, atau CLOSED.")
		}
		created, err := repo.CreateBudgetPlan(c.UserContext(), p.ID, in)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "BUDGET_CREATE_ERROR", "Gagal menyimpan pos anggaran RKAS.")
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	fin.Patch("/budgets/:id", sharedmw.RequirePermission("finance.manage"), func(c *fiber.Ctx) error {
		var in opspg.BudgetPlan
		if err := c.BodyParser(&in); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format pembaruan pos anggaran tidak valid.")
		}
		in.FundSource = strings.ToUpper(strings.TrimSpace(in.FundSource))
		in.AccountCode = strings.TrimSpace(in.AccountCode)
		in.ActivityName = strings.TrimSpace(in.ActivityName)
		in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
		if in.FundSource != "" && !validFundSources[in.FundSource] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_FUND_SOURCE", "fundSource harus BOS, BOP, COMMITTEE, atau OTHER.")
		}
		if in.Status != "" && !validBudgetStatuses[in.Status] {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "status harus DRAFT, APPROVED, atau CLOSED.")
		}
		if in.AllocatedAmount < 0 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "allocatedAmount harus lebih besar dari 0.")
		}
		if err := repo.UpdateBudgetPlan(c.UserContext(), c.Params("id"), in); err != nil {
			if errors.Is(err, opspg.ErrBudgetNotFound) {
				return response.Error(c, fiber.StatusNotFound, "BUDGET_NOT_FOUND", "Pos anggaran RKAS tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "BUDGET_UPDATE_ERROR", "Gagal memperbarui pos anggaran RKAS.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "updated": true})
	})

	fin.Delete("/budgets/:id", sharedmw.RequirePermission("finance.manage"), func(c *fiber.Ctx) error {
		if err := repo.DeleteBudgetPlan(c.UserContext(), c.Params("id")); err != nil {
			if errors.Is(err, opspg.ErrBudgetNotFound) {
				return response.Error(c, fiber.StatusNotFound, "BUDGET_NOT_FOUND", "Pos anggaran RKAS tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "BUDGET_DELETE_ERROR", "Gagal menghapus pos anggaran RKAS.")
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})
}
