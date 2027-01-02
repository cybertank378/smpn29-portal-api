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

type stubFinanceSPJRepo struct {
	forbidden  bool
	verified   bool
	spjMissing bool
}

func (stubFinanceSPJRepo) ListSPJDocuments(_ context.Context, disbursementID string) ([]opspg.SPJDocument, error) {
	return []opspg.SPJDocument{{ID: "spj-1", DisbursementID: disbursementID, DocType: "RECEIPT", Title: "Nota Toko"}}, nil
}
func (s stubFinanceSPJRepo) CreateSPJDocument(_ context.Context, disbursementID, _ string, _ bool, in opspg.SPJDocument) (opspg.SPJDocument, error) {
	if s.forbidden {
		return opspg.SPJDocument{}, opspg.ErrSPJForbidden
	}
	in.ID = "spj-new"
	in.DisbursementID = disbursementID
	return in, nil
}
func (s stubFinanceSPJRepo) DeleteSPJDocument(_ context.Context, _, _ string, _ bool) error {
	if s.forbidden {
		return opspg.ErrSPJForbidden
	}
	if s.verified {
		return opspg.ErrSPJAlreadyVerified
	}
	return nil
}
func (s stubFinanceSPJRepo) VerifyDisbursementSPJ(_ context.Context, _ string) error {
	if s.spjMissing {
		return opspg.ErrSPJRequired
	}
	return nil
}

func TestFinanceSPJ_VaultVerifyAndFileRBAC(t *testing.T) {
	newApp := func(repo stubFinanceSPJRepo, roles, perms []string) *fiber.App {
		app := fiber.New()
		RegisterFinanceSPJRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "u-1", Roles: roles, Permissions: perms})
			return c.Next()
		}, repo)
		return app
	}

	// 1. Upload & list SPJ -> 201 / 200
	appTreas := newApp(stubFinanceSPJRepo{}, []string{"TREASURER"}, []string{"finance.manage", "finance.read"})
	resp, _ := appTreas.Test(httptest.NewRequest(http.MethodGet, "/api/v1/finance/disbursements/dr-1/spj", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET SPJ seharusnya 200, dapat %d", resp.StatusCode)
	}

	spjBody := []byte(`{"docType":"RECEIPT","title":"Nota Pembelian ATK","fileKey":"spj/2027/nota-1.pdf"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/finance/disbursements/dr-1/spj", bytes.NewReader(spjBody))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTreas.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST SPJ seharusnya 201, dapat %d", resp.StatusCode)
	}

	// 2. Delete SPJ yang sudah SPJ_VERIFIED -> 400
	appVer := newApp(stubFinanceSPJRepo{verified: true}, []string{"TREASURER"}, []string{"finance.manage"})
	resp, _ = appVer.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/finance/spj/spj-1", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("hapus SPJ sudah terverifikasi seharusnya 400, dapat %d", resp.StatusCode)
	}

	// 3. Verify SPJ kosong -> 400 SPJ_REQUIRED; ada dokumen -> 200 SPJ_VERIFIED
	appEmpty := newApp(stubFinanceSPJRepo{spjMissing: true}, []string{"TREASURER"}, []string{"finance.manage"})
	resp, _ = appEmpty.Test(httptest.NewRequest(http.MethodPatch, "/api/v1/finance/disbursements/dr-1/verify-spj", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("verify SPJ kosong seharusnya 400, dapat %d", resp.StatusCode)
	}
	resp, _ = appTreas.Test(httptest.NewRequest(http.MethodPatch, "/api/v1/finance/disbursements/dr-1/verify-spj", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("verify SPJ dengan dokumen seharusnya 200, dapat %d", resp.StatusCode)
	}

	// 4. RBAC file finance_spj
	meta := domain.FileMetadata{ID: "spj-1", Source: "finance_spj", OwnerUserID: "uploader-1"}
	if !domain.CanReadFile("uploader-1", []string{"TEACHER"}, nil, nil, meta) {
		t.Fatal("uploader SPJ seharusnya diizinkan membaca filenya sendiri")
	}
	if !domain.CanReadFile("treas-1", []string{"TREASURER"}, nil, nil, meta) {
		t.Fatal("TREASURER seharusnya diizinkan membaca file SPJ")
	}
	if !domain.CanReadFile("kepsek-1", []string{"PRINCIPAL"}, nil, nil, meta) {
		t.Fatal("PRINCIPAL seharusnya diizinkan membaca file SPJ")
	}
	if domain.CanReadFile("student-1", []string{"STUDENT"}, []string{"profile.read"}, nil, meta) {
		t.Fatal("STUDENT tidak boleh membaca file SPJ")
	}
}
