package http

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/csvutil"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
)

// FinanceReportsRepository mendefinisikan query analitik & laporan BKU.
type FinanceReportsRepository interface {
	GetFinanceOverview(ctx context.Context, fiscalYear int) (opspg.FinanceOverview, error)
	ListBKURows(ctx context.Context, fiscalYear, month int, fundSource string) ([]opspg.BKURow, error)
	ListRealizationReport(ctx context.Context, fiscalYear int, fundSource string) ([]opspg.RealizationRow, error)
}

// RegisterFinanceReportsRoutes mendaftarkan endpoint analitik & ekspor CSV BKU pada /api/v1/finance.
func RegisterFinanceReportsRoutes(app *fiber.App, requireAuth fiber.Handler, repo FinanceReportsRepository) {
	fin := app.Group("/api/v1/finance", requireAuth, requireFinanceRead())

	fin.Get("/overview", func(c *fiber.Ctx) error {
		year := time.Now().Year()
		if raw := strings.TrimSpace(c.Query("fiscalYear")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 2000 || v > 2100 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_FISCAL_YEAR", "Parameter fiscalYear tidak valid.")
			}
			year = v
		}
		ov, err := repo.GetFinanceOverview(c.UserContext(), year)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "FINANCE_OVERVIEW_ERROR", "Gagal memuat ringkasan keuangan.")
		}
		return response.OK(c, ov)
	})

	fin.Get("/reports/bku", func(c *fiber.Ctx) error {
		fiscalYear := 0
		if raw := strings.TrimSpace(c.Query("fiscalYear")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 2000 || v > 2100 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_FISCAL_YEAR", "Parameter fiscalYear tidak valid.")
			}
			fiscalYear = v
		}
		month := 0
		if raw := strings.TrimSpace(c.Query("month")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 || v > 12 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_MONTH", "Parameter month harus bernilai 1–12.")
			}
			month = v
		}
		fundSource := strings.ToUpper(strings.TrimSpace(c.Query("fundSource")))
		rows, err := repo.ListBKURows(c.UserContext(), fiscalYear, month, fundSource)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "BKU_REPORT_ERROR", "Gagal memuat laporan BKU.")
		}

		// Hitung saldo berjalan kronologis
		var balance int64
		for i := range rows {
			balance += rows[i].Income - rows[i].Expense
			rows[i].RunningBalance = balance
		}

		if strings.EqualFold(strings.TrimSpace(c.Query("format")), "csv") {
			headers := []string{"Tanggal", "No Bukti", "Sumber Dana", "Kode Rekening", "Uraian", "Pemasukan", "Pengeluaran", "Saldo"}
			csvRows := make([][]string, 0, len(rows))
			for _, r := range rows {
				csvRows = append(csvRows, []string{
					r.TransactionDate,
					r.ReceiptNumber,
					r.FundSource,
					r.AccountCode,
					r.Description,
					strconv.FormatInt(r.Income, 10),
					strconv.FormatInt(r.Expense, 10),
					strconv.FormatInt(r.RunningBalance, 10),
				})
			}
			data, encErr := csvutil.Encode(headers, csvRows)
			if encErr != nil {
				return response.Error(c, fiber.StatusInternalServerError, "CSV_ENCODE_ERROR", "Gagal membuat file CSV laporan BKU.")
			}
			filename := "laporan-bku.csv"
			if fiscalYear > 0 {
				filename = fmt.Sprintf("laporan-bku-%d.csv", fiscalYear)
			}
			c.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
			c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, filename))
			c.Set("Cache-Control", "private, no-store")
			return c.Status(fiber.StatusOK).Send(data)
		}

		return response.OKWithMeta(c, rows, fiber.Map{
			"total":          len(rows),
			"fiscalYear":     fiscalYear,
			"month":          month,
			"fundSource":     fundSource,
			"closingBalance": balance,
		})
	})

	fin.Get("/reports/realization", func(c *fiber.Ctx) error {
		fiscalYear := 0
		if raw := strings.TrimSpace(c.Query("fiscalYear")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 2000 || v > 2100 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_FISCAL_YEAR", "Parameter fiscalYear tidak valid.")
			}
			fiscalYear = v
		}
		fundSource := strings.ToUpper(strings.TrimSpace(c.Query("fundSource")))
		rows, err := repo.ListRealizationReport(c.UserContext(), fiscalYear, fundSource)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "REALIZATION_REPORT_ERROR", "Gagal memuat laporan realisasi anggaran.")
		}
		if strings.EqualFold(strings.TrimSpace(c.Query("format")), "csv") {
			headers := []string{"Sumber Dana", "Kode Rekening", "Kegiatan", "Pagu", "Terealisasi", "Sisa Pagu", "Serapan %", "Jumlah SPJ Terverifikasi"}
			csvRows := make([][]string, 0, len(rows))
			for _, r := range rows {
				csvRows = append(csvRows, []string{
					r.FundSource,
					r.AccountCode,
					r.ActivityName,
					strconv.FormatInt(r.AllocatedAmount, 10),
					strconv.FormatInt(r.RealizedAmount, 10),
					strconv.FormatInt(r.RemainingAmount, 10),
					fmt.Sprintf("%.2f", r.RealizationPercent),
					strconv.FormatInt(r.VerifiedSPJCount, 10),
				})
			}
			data, encErr := csvutil.Encode(headers, csvRows)
			if encErr != nil {
				return response.Error(c, fiber.StatusInternalServerError, "CSV_ENCODE_ERROR", "Gagal membuat file CSV laporan realisasi.")
			}
			filename := "laporan-realisasi.csv"
			if fiscalYear > 0 {
				filename = fmt.Sprintf("laporan-realisasi-%d.csv", fiscalYear)
			}
			c.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
			c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, filename))
			c.Set("Cache-Control", "private, no-store")
			return c.Status(fiber.StatusOK).Send(data)
		}
		return response.OKWithMeta(c, rows, fiber.Map{
			"total":      len(rows),
			"fiscalYear": fiscalYear,
			"fundSource": fundSource,
		})
	})
}
