package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
)

type stubFinanceBudgetRepo struct{}

func (stubFinanceBudgetRepo) ListBudgetPlans(_ context.Context, _ int, _, _ string) ([]opspg.BudgetPlan, error) {
	return []opspg.BudgetPlan{{ID: "bp-1", FiscalYear: 2027, FundSource: "BOS", AllocatedAmount: 50000000, CommittedAmount: 5000000, RealizedAmount: 10000000, RemainingAmount: 35000000}}, nil
}
func (stubFinanceBudgetRepo) BulkUpsertBudgetPlans(_ context.Context, _ string, items []opspg.BudgetPlan) (int, int, []string) {
	return len(items), 0, []string{}
}
func (stubFinanceBudgetRepo) CreateBudgetPlan(_ context.Context, _ string, in opspg.BudgetPlan) (opspg.BudgetPlan, error) {
	in.ID = "bp-new"
	return in, nil
}
func (stubFinanceBudgetRepo) UpdateBudgetPlan(_ context.Context, _ string, _ opspg.BudgetPlan) error {
	return nil
}
func (stubFinanceBudgetRepo) DeleteBudgetPlan(_ context.Context, _ string) error {
	return nil
}

func TestFinanceBudgets_RBACAndValidation(t *testing.T) {
	newApp := func(perms ...string) *fiber.App {
		app := fiber.New()
		RegisterFinanceRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "u-1", Permissions: perms})
			return c.Next()
		}, stubFinanceBudgetRepo{})
		return app
	}

	// 1. PRINCIPAL (finance.read) boleh GET -> 200, tapi tidak boleh POST -> 403
	appPrincipal := newApp("finance.read")
	resp, _ := appPrincipal.Test(httptest.NewRequest(http.MethodGet, "/api/v1/finance/budgets?fiscalYear=2027&fundSource=BOS", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PRINCIPAL GET budgets seharusnya 200, dapat %d", resp.StatusCode)
	}

	valid := []byte(`{"fiscalYear":2027,"fundSource":"BOS","accountCode":"5.1.02","activityName":"Pengadaan ATK","allocatedAmount":15000000}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/finance/budgets", bytes.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appPrincipal.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PRINCIPAL tanpa finance.manage POST budgets seharusnya 403, dapat %d", resp.StatusCode)
	}

	// 2. TREASURER (finance.manage): 201/200, allocatedAmount <= 0 -> 400
	appTreas := newApp("finance.manage", "finance.read")
	req = httptest.NewRequest(http.MethodPost, "/api/v1/finance/budgets", bytes.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTreas.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("TREASURER POST budgets valid seharusnya 201, dapat %d", resp.StatusCode)
	}

	invalid := []byte(`{"fiscalYear":2027,"fundSource":"BOS","accountCode":"5.1.02","activityName":"Test","allocatedAmount":0}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/finance/budgets", bytes.NewReader(invalid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTreas.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("allocatedAmount=0 seharusnya 400, dapat %d", resp.StatusCode)
	}

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/finance/budgets/bp-1", bytes.NewReader([]byte(`{"status":"APPROVED"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTreas.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH budgets seharusnya 200, dapat %d", resp.StatusCode)
	}

	resp, _ = appTreas.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/finance/budgets/bp-1", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE budgets seharusnya 200, dapat %d", resp.StatusCode)
	}

	// 3. Bulk import ARKAS/e-BOP -> 200
	impBody := []byte(`{"items":[{"fiscalYear":2027,"fundSource":"BOS","accountCode":"5.1.02.01","activityName":"Belanja ATK","allocatedAmount":12000000}]}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/finance/budgets/import", bytes.NewReader(impBody))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTreas.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST budgets/import valid seharusnya 200, dapat %d", resp.StatusCode)
	}
}
