package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// FundSourceBreakdown merangkum pagu, pemasukan, pengeluaran, dan saldo per sumber dana.
type FundSourceBreakdown struct {
	FundSource string `json:"fundSource"`
	Allocated  int64  `json:"allocated"`
	Income     int64  `json:"income"`
	Expense    int64  `json:"expense"`
	Balance    int64  `json:"balance"`
}

// FinanceOverview merangkum dashboard keuangan sekolah per tahun anggaran.
type FinanceOverview struct {
	FiscalYear                int                   `json:"fiscalYear"`
	TotalAllocated            int64                 `json:"totalAllocated"`
	TotalCommitted            int64                 `json:"totalCommitted"`
	TotalRealized             int64                 `json:"totalRealized"`
	RemainingBudget           int64                 `json:"remainingBudget"`
	TotalIncome               int64                 `json:"totalIncome"`
	TotalExpense              int64                 `json:"totalExpense"`
	CurrentBalance            int64                 `json:"currentBalance"`
	RealizationPercent        float64               `json:"realizationPercent"`
	PendingDisbursementsCount int64                 `json:"pendingDisbursementsCount"`
	PendingApprovalsCount     int64                 `json:"pendingApprovalsCount"`
	AwaitingSpjCount          int64                 `json:"awaitingSpjCount"`
	BreakdownByFundSource     []FundSourceBreakdown `json:"breakdownByFundSource"`
}

// RealizationRow merepresentasikan satu baris laporan realisasi anggaran & kelengkapan SPJ.
type RealizationRow struct {
	FundSource         string  `json:"fundSource"`
	AccountCode        string  `json:"accountCode"`
	ActivityName       string  `json:"activityName"`
	AllocatedAmount    int64   `json:"allocatedAmount"`
	RealizedAmount     int64   `json:"realizedAmount"`
	RemainingAmount    int64   `json:"remainingAmount"`
	RealizationPercent float64 `json:"realizationPercent"`
	VerifiedSPJCount   int64   `json:"verifiedSpjCount"`
}

// BKURow merepresentasikan satu baris laporan Buku Kas Umum beserta saldo berjalan.
type BKURow struct {
	TransactionDate string `json:"transactionDate"`
	ReceiptNumber   string `json:"receiptNumber"`
	FundSource      string `json:"fundSource"`
	AccountCode     string `json:"accountCode"`
	Description     string `json:"description"`
	Income          int64  `json:"income"`
	Expense         int64  `json:"expense"`
	RunningBalance  int64  `json:"runningBalance"`
}

// GetFinanceOverview memuat ringkasan dashboard keuangan per fiscalYear.
func (r *Repository) GetFinanceOverview(ctx context.Context, fiscalYear int) (FinanceOverview, error) {
	if r.pool == nil {
		return FinanceOverview{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	ov := FinanceOverview{
		FiscalYear:            fiscalYear,
		BreakdownByFundSource: make([]FundSourceBreakdown, 0),
	}

	if err := r.pool.QueryRow(qCtx, `
		SELECT
			COALESCE((SELECT SUM(allocated_amount) FROM budget_plans WHERE fiscal_year = $1), 0),
			COALESCE((SELECT SUM(dr.amount) FROM disbursement_requests dr INNER JOIN budget_plans bp ON bp.id = dr.budget_plan_id WHERE bp.fiscal_year = $1 AND dr.status = 'APPROVED'), 0),
			COALESCE((SELECT SUM(amount) FROM cash_transactions WHERE EXTRACT(YEAR FROM transaction_date)::int = $1 AND transaction_type = 'INCOME'), 0),
			COALESCE((SELECT SUM(amount) FROM cash_transactions WHERE EXTRACT(YEAR FROM transaction_date)::int = $1 AND transaction_type = 'EXPENSE'), 0),
			(SELECT COUNT(*) FROM disbursement_requests WHERE status = 'PENDING'),
			(SELECT COUNT(*) FROM disbursement_requests WHERE status = 'DISBURSED')
	`, fiscalYear).Scan(&ov.TotalAllocated, &ov.TotalCommitted, &ov.TotalIncome, &ov.TotalExpense, &ov.PendingDisbursementsCount, &ov.AwaitingSpjCount); err != nil {
		return FinanceOverview{}, fmt.Errorf("gagal memuat ringkasan keuangan: %w", err)
	}
	ov.TotalRealized = ov.TotalExpense
	ov.RemainingBudget = ov.TotalAllocated - ov.TotalCommitted - ov.TotalRealized
	ov.PendingApprovalsCount = ov.PendingDisbursementsCount
	ov.CurrentBalance = ov.TotalIncome - ov.TotalExpense
	if ov.TotalAllocated > 0 {
		ov.RealizationPercent = float64(ov.TotalRealized) / float64(ov.TotalAllocated) * 100
	}

	rows, err := r.pool.Query(qCtx, `
		WITH sources AS (
			SELECT fund_source FROM budget_plans WHERE fiscal_year = $1
			UNION
			SELECT fund_source FROM cash_transactions WHERE EXTRACT(YEAR FROM transaction_date)::int = $1
		)
		SELECT
			s.fund_source,
			COALESCE((SELECT SUM(bp.allocated_amount) FROM budget_plans bp WHERE bp.fiscal_year = $1 AND bp.fund_source = s.fund_source), 0),
			COALESCE((SELECT SUM(ct.amount) FROM cash_transactions ct WHERE EXTRACT(YEAR FROM ct.transaction_date)::int = $1 AND ct.fund_source = s.fund_source AND ct.transaction_type = 'INCOME'), 0),
			COALESCE((SELECT SUM(ct.amount) FROM cash_transactions ct WHERE EXTRACT(YEAR FROM ct.transaction_date)::int = $1 AND ct.fund_source = s.fund_source AND ct.transaction_type = 'EXPENSE'), 0)
		FROM sources s
		ORDER BY s.fund_source ASC
	`, fiscalYear)
	if err != nil {
		return FinanceOverview{}, fmt.Errorf("gagal memuat breakdown sumber dana: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var b FundSourceBreakdown
		if scanErr := rows.Scan(&b.FundSource, &b.Allocated, &b.Income, &b.Expense); scanErr != nil {
			return FinanceOverview{}, fmt.Errorf("gagal memindai breakdown sumber dana: %w", scanErr)
		}
		b.Balance = b.Income - b.Expense
		ov.BreakdownByFundSource = append(ov.BreakdownByFundSource, b)
	}
	return ov, rows.Err()
}

// ListBKURows memuat baris laporan Buku Kas Umum secara kronologis untuk kalkulasi saldo berjalan.
func (r *Repository) ListBKURows(ctx context.Context, fiscalYear, month int, fundSource string) ([]BKURow, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT ct.transaction_date::text,
		       COALESCE(ct.receipt_number, ''),
		       ct.fund_source,
		       COALESCE(bp.account_code, ''),
		       ct.description,
		       CASE WHEN ct.transaction_type = 'INCOME' THEN ct.amount ELSE 0 END AS income,
		       CASE WHEN ct.transaction_type = 'EXPENSE' THEN ct.amount ELSE 0 END AS expense
		FROM cash_transactions ct
		LEFT JOIN budget_plans bp ON bp.id = ct.budget_plan_id
		WHERE ($1 = 0 OR EXTRACT(YEAR FROM ct.transaction_date)::int = $1)
		  AND ($2 = 0 OR EXTRACT(MONTH FROM ct.transaction_date)::int = $2)
		  AND ($3 = '' OR ct.fund_source = $3)
		ORDER BY ct.transaction_date ASC, ct.created_at ASC
	`, fiscalYear, month, strings.ToUpper(strings.TrimSpace(fundSource)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat laporan BKU: %w", err)
	}
	defer rows.Close()

	items := make([]BKURow, 0)
	for rows.Next() {
		var row BKURow
		if scanErr := rows.Scan(
			&row.TransactionDate, &row.ReceiptNumber, &row.FundSource,
			&row.AccountCode, &row.Description, &row.Income, &row.Expense,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai baris BKU: %w", scanErr)
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

// ListRealizationReport memuat laporan realisasi anggaran & jumlah SPJ terverifikasi per pos RKAS.
func (r *Repository) ListRealizationReport(ctx context.Context, fiscalYear int, fundSource string) ([]RealizationRow, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT bp.fund_source, bp.account_code, bp.activity_name, bp.allocated_amount,
		       GREATEST(
		           COALESCE((SELECT SUM(ct.amount) FROM cash_transactions ct WHERE ct.budget_plan_id = bp.id AND ct.transaction_type = 'EXPENSE'), 0),
		           COALESCE((SELECT SUM(dr.amount) FROM disbursement_requests dr WHERE dr.budget_plan_id = bp.id AND dr.status IN ('DISBURSED', 'SPJ_VERIFIED')), 0)
		       ) AS realized_amount,
		       COALESCE((SELECT COUNT(*) FROM disbursement_requests dr WHERE dr.budget_plan_id = bp.id AND dr.status = 'SPJ_VERIFIED'), 0) AS verified_spj_count
		FROM budget_plans bp
		WHERE ($1 = 0 OR bp.fiscal_year = $1)
		  AND ($2 = '' OR bp.fund_source = $2)
		ORDER BY bp.fund_source ASC, bp.account_code ASC
	`, fiscalYear, strings.ToUpper(strings.TrimSpace(fundSource)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat laporan realisasi anggaran: %w", err)
	}
	defer rows.Close()

	items := make([]RealizationRow, 0)
	for rows.Next() {
		var row RealizationRow
		if scanErr := rows.Scan(&row.FundSource, &row.AccountCode, &row.ActivityName, &row.AllocatedAmount, &row.RealizedAmount, &row.VerifiedSPJCount); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai baris realisasi anggaran: %w", scanErr)
		}
		row.RemainingAmount = row.AllocatedAmount - row.RealizedAmount
		if row.AllocatedAmount > 0 {
			row.RealizationPercent = float64(row.RealizedAmount) / float64(row.AllocatedAmount) * 100
		}
		items = append(items, row)
	}
	return items, rows.Err()
}
