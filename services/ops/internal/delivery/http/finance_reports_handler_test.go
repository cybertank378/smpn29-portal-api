package http

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
)

type stubFinanceReportsRepo struct{}

func (stubFinanceReportsRepo) GetFinanceOverview(_ context.Context, year int) (opspg.FinanceOverview, error) {
	return opspg.FinanceOverview{
		FiscalYear:                year,
		TotalAllocated:            100000000,
		TotalIncome:               80000000,
		TotalExpense:              25000000,
		CurrentBalance:            55000000,
		RealizationPercent:        25,
		PendingDisbursementsCount: 3,
		BreakdownByFundSource: []opspg.FundSourceBreakdown{
			{FundSource: "BOS", Allocated: 100000000, Income: 80000000, Expense: 25000000, Balance: 55000000},
		},
	}, nil
}

func (stubFinanceReportsRepo) ListBKURows(_ context.Context, _, _ int, _ string) ([]opspg.BKURow, error) {
	return []opspg.BKURow{
		{TransactionDate: "2027-01-05", ReceiptNumber: "BKU-01", FundSource: "BOS", AccountCode: "4.1.01", Description: "Pencairan BOS Tahap 1", Income: 10000000, Expense: 0},
		{TransactionDate: "2027-01-10", ReceiptNumber: "BKU-02", FundSource: "BOS", AccountCode: "5.1.02", Description: "=SUM(A1) ATK", Income: 0, Expense: 3000000},
	}, nil
}

func (stubFinanceReportsRepo) ListRealizationReport(_ context.Context, _ int, _ string) ([]opspg.RealizationRow, error) {
	return []opspg.RealizationRow{
		{FundSource: "BOS", AccountCode: "5.1.02", ActivityName: "ATK", AllocatedAmount: 10000000, RealizedAmount: 5000000, RemainingAmount: 5000000, RealizationPercent: 50, VerifiedSPJCount: 2},
	}, nil
}

func TestFinanceReports_RunningBalanceAndCSV(t *testing.T) {
	newApp := func(perms ...string) *fiber.App {
		app := fiber.New()
		RegisterFinanceReportsRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "u-1", Permissions: perms})
			return c.Next()
		}, stubFinanceReportsRepo{})
		return app
	}

	// 1. Tanpa izin -> 403
	appDenied := newApp("profile.read")
	resp, _ := appDenied.Test(httptest.NewRequest(http.MethodGet, "/api/v1/finance/overview", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("tanpa izin finance seharusnya 403, dapat %d", resp.StatusCode)
	}

	app := newApp("finance.read")

	// 2. Overview -> 200
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/finance/overview?fiscalYear=2027", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET finance overview seharusnya 200, dapat %d", resp.StatusCode)
	}

	// 3. BKU JSON -> verifikasi saldo berjalan
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/finance/reports/bku?fiscalYear=2027&format=json", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET BKU JSON seharusnya 200, dapat %d", resp.StatusCode)
	}
	var body struct {
		Data []opspg.BKURow `json:"data"`
		Meta struct {
			ClosingBalance int64 `json:"closingBalance"`
		} `json:"meta"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	_ = resp.Body.Close()
	if len(body.Data) != 2 || body.Data[0].RunningBalance != 10000000 || body.Data[1].RunningBalance != 7000000 || body.Meta.ClosingBalance != 7000000 {
		t.Fatalf("saldo berjalan tidak sesuai: %+v meta=%+v", body.Data, body.Meta)
	}

	// 4. BKU CSV -> header aman & sanitasi formula injection
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/finance/reports/bku?fiscalYear=2027&format=csv", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET BKU CSV seharusnya 200, dapat %d", resp.StatusCode)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/csv") {
		t.Fatalf("Content-Type seharusnya text/csv, dapat %s", resp.Header.Get("Content-Type"))
	}
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("Content-Disposition seharusnya attachment, dapat %s", resp.Header.Get("Content-Disposition"))
	}
	if resp.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("Cache-Control seharusnya private, no-store, dapat %s", resp.Header.Get("Cache-Control"))
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	csvText := string(raw)
	if !strings.Contains(csvText, "Tanggal,No Bukti,Sumber Dana,Kode Rekening,Uraian,Pemasukan,Pengeluaran,Saldo") {
		t.Fatalf("header CSV tidak sesuai: %s", csvText)
	}
	if !strings.Contains(csvText, "'=SUM(A1) ATK") {
		t.Fatalf("sanitasi formula injection CSV tidak bekerja: %s", csvText)
	}

	// 5. Realization CSV
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/finance/reports/realization?fiscalYear=2027&format=csv", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET realization CSV seharusnya 200, dapat %d", resp.StatusCode)
	}
	rawReal, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(rawReal), "Sumber Dana,Kode Rekening,Kegiatan,Pagu,Terealisasi,Sisa Pagu,Serapan %,Jumlah SPJ Terverifikasi") {
		t.Fatalf("header CSV realisasi tidak sesuai: %s", string(rawReal))
	}
}
