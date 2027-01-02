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
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

type stubFinanceBKURepo struct {
	budgetExceeded bool
	notApproved    bool
}

func (stubFinanceBKURepo) ListCashTransactions(_ context.Context, _, _ int, _, _ string, _ domain.Pagination) ([]opspg.CashTransaction, int, error) {
	return []opspg.CashTransaction{{ID: "tx-1", TransactionType: "EXPENSE", Amount: 500000}}, 1, nil
}
func (s stubFinanceBKURepo) CreateCashTransaction(_ context.Context, _ string, in opspg.CashTransaction) (opspg.CashTransaction, error) {
	if s.budgetExceeded {
		return opspg.CashTransaction{}, opspg.ErrBudgetExceeded
	}
	in.ID = "tx-new"
	return in, nil
}
func (stubFinanceBKURepo) UpdateCashTransaction(_ context.Context, _ string, _ opspg.CashTransaction) error {
	return nil
}
func (stubFinanceBKURepo) DeleteCashTransaction(_ context.Context, _ string) error {
	return nil
}
func (stubFinanceBKURepo) ListDisbursementRequests(_ context.Context, _ string, _ bool, _ string) ([]opspg.DisbursementRequest, error) {
	return []opspg.DisbursementRequest{{ID: "dr-1", Status: "PENDING"}}, nil
}
func (stubFinanceBKURepo) CreateDisbursementRequest(_ context.Context, _ string, in opspg.DisbursementRequest) (opspg.DisbursementRequest, error) {
	in.ID = "dr-new"
	in.Status = "PENDING"
	return in, nil
}
func (stubFinanceBKURepo) ApproveDisbursementRequest(_ context.Context, _, _, _ string) error {
	return nil
}
func (s stubFinanceBKURepo) DisburseRequest(_ context.Context, _, _ string) (opspg.CashTransaction, error) {
	if s.notApproved {
		return opspg.CashTransaction{}, opspg.ErrDisbursementNotApproved
	}
	return opspg.CashTransaction{ID: "tx-disb", TransactionType: "EXPENSE", Amount: 2000000}, nil
}

func TestFinanceBKU_BudgetExceededAndDisburseFlow(t *testing.T) {
	newApp := func(repo stubFinanceBKURepo, roles, perms []string) *fiber.App {
		app := fiber.New()
		RegisterFinanceBKURoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "u-1", Roles: roles, Permissions: perms})
			return c.Next()
		}, repo)
		return app
	}

	// 1. 409 BUDGET_EXCEEDED saat EXPENSE melebihi pagu
	appExceed := newApp(stubFinanceBKURepo{budgetExceeded: true}, []string{"TREASURER"}, []string{"finance.manage"})
	txBody := []byte(`{"budgetPlanId":"bp-1","transactionType":"EXPENSE","fundSource":"BOS","amount":99999999,"description":"Over budget"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/finance/transactions", bytes.NewReader(txBody))
	req.Header.Set("Content-Type", "application/json")
	resp, _ := appExceed.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("pengeluaran melebihi pagu seharusnya 409, dapat %d", resp.StatusCode)
	}

	// 2. APPROVE (Kepala Sekolah) -> 200, DISBURSE (Bendahara) -> 200
	appKepsek := newApp(stubFinanceBKURepo{}, []string{"PRINCIPAL"}, []string{"approvals.manage", "finance.read"})
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/finance/disbursements/dr-1/approve", bytes.NewReader([]byte(`{"status":"APPROVED"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appKepsek.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("approve oleh PRINCIPAL seharusnya 200, dapat %d", resp.StatusCode)
	}

	appTreas := newApp(stubFinanceBKURepo{}, []string{"TREASURER"}, []string{"finance.manage", "finance.read"})
	resp, _ = appTreas.Test(httptest.NewRequest(http.MethodPatch, "/api/v1/finance/disbursements/dr-1/disburse", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("disburse APPROVED oleh TREASURER seharusnya 200, dapat %d", resp.StatusCode)
	}

	// 3. Disburse pengajuan belum APPROVED -> 409
	appNotApp := newApp(stubFinanceBKURepo{notApproved: true}, []string{"TREASURER"}, []string{"finance.manage"})
	resp, _ = appNotApp.Test(httptest.NewRequest(http.MethodPatch, "/api/v1/finance/disbursements/dr-1/disburse", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("disburse belum APPROVED seharusnya 409, dapat %d", resp.StatusCode)
	}

	// 4. RBAC file bukti SPJ (finance_receipt)
	meta := domain.FileMetadata{ID: "spj-1", Source: "finance_receipt", OwnerUserID: "u-treas"}
	if !domain.CanReadFile("u-1", []string{"TREASURER"}, nil, nil, meta) {
		t.Fatal("TREASURER seharusnya boleh mengakses bukti SPJ")
	}
	if !domain.CanReadFile("u-2", []string{"PRINCIPAL"}, nil, nil, meta) {
		t.Fatal("PRINCIPAL seharusnya boleh mengakses bukti SPJ")
	}
	if !domain.CanReadFile("u-3", []string{"STAFF"}, []string{"finance.read"}, nil, meta) {
		t.Fatal("pemilik finance.read seharusnya boleh mengakses bukti SPJ")
	}
	if domain.CanReadFile("u-4", []string{"STUDENT"}, []string{"profile.read"}, nil, meta) {
		t.Fatal("STUDENT tidak boleh mengakses bukti SPJ")
	}
}
