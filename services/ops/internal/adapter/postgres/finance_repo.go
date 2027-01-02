package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrBudgetNotFound = errors.New("pos anggaran RKAS tidak ditemukan")

// BudgetPlan merepresentasikan satu pos anggaran RKAS beserta realisasi, komitmen, & sisa pagu.
type BudgetPlan struct {
	ID              string  `json:"id"`
	FiscalYear      int     `json:"fiscalYear"`
	FundSource      string  `json:"fundSource"`
	AccountCode     string  `json:"accountCode"`
	ActivityName    string  `json:"activityName"`
	AllocatedAmount int64   `json:"allocatedAmount"`
	CommittedAmount int64   `json:"committedAmount"`
	RealizedAmount  int64   `json:"realizedAmount"`
	RemainingAmount int64   `json:"remainingAmount"`
	SourceReference *string `json:"sourceReference,omitempty"`
	Status          string  `json:"status"`
	CreatedBy       *string `json:"createdBy,omitempty"`
}

// ListBudgetPlans memuat daftar pos anggaran RKAS beserta kalkulasi committedAmount, realizedAmount & remainingAmount.
func (r *Repository) ListBudgetPlans(ctx context.Context, fiscalYear int, fundSource, status string) ([]BudgetPlan, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT bp.id::text, bp.fiscal_year, bp.fund_source, bp.account_code, bp.activity_name,
		       bp.allocated_amount,
		       COALESCE((SELECT SUM(dr.amount) FROM disbursement_requests dr WHERE dr.budget_plan_id = bp.id AND dr.status = 'APPROVED'), 0) AS committed_amount,
		       GREATEST(
		           COALESCE((SELECT SUM(ct.amount) FROM cash_transactions ct WHERE ct.budget_plan_id = bp.id AND ct.transaction_type = 'EXPENSE'), 0),
		           COALESCE((SELECT SUM(dr.amount) FROM disbursement_requests dr WHERE dr.budget_plan_id = bp.id AND dr.status IN ('DISBURSED', 'SPJ_VERIFIED')), 0)
		       ) AS realized_amount,
		       bp.source_reference, bp.status, bp.created_by::text
		FROM budget_plans bp
		WHERE ($1 = 0 OR bp.fiscal_year = $1)
		  AND ($2 = '' OR bp.fund_source = $2)
		  AND ($3 = '' OR bp.status = $3)
		ORDER BY bp.fiscal_year DESC, bp.fund_source ASC, bp.account_code ASC
	`, fiscalYear, strings.ToUpper(strings.TrimSpace(fundSource)), strings.ToUpper(strings.TrimSpace(status)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar RKAS: %w", err)
	}
	defer rows.Close()

	items := make([]BudgetPlan, 0)
	for rows.Next() {
		var bp BudgetPlan
		if scanErr := rows.Scan(
			&bp.ID, &bp.FiscalYear, &bp.FundSource, &bp.AccountCode, &bp.ActivityName,
			&bp.AllocatedAmount, &bp.CommittedAmount, &bp.RealizedAmount,
			&bp.SourceReference, &bp.Status, &bp.CreatedBy,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai pos anggaran RKAS: %w", scanErr)
		}
		bp.RemainingAmount = bp.AllocatedAmount - bp.CommittedAmount - bp.RealizedAmount
		items = append(items, bp)
	}
	return items, rows.Err()
}

// BulkUpsertBudgetPlans mengimpor/memperbarui pos pagu RKAS dari ARKAS/e-BOP (maks 1.000 baris).
func (r *Repository) BulkUpsertBudgetPlans(ctx context.Context, createdBy string, items []BudgetPlan) (int, int, []string) {
	if r.pool == nil {
		return 0, len(items), []string{"koneksi pool PostgreSQL belum diinisialisasi"}
	}
	qCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	inserted := 0
	failed := 0
	errs := make([]string, 0)
	for i, it := range items {
		_, err := r.pool.Exec(qCtx, `
			INSERT INTO budget_plans (fiscal_year, fund_source, account_code, activity_name, allocated_amount, source_reference, status, created_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, 'APPROVED', $7::uuid, NOW())
			ON CONFLICT (fiscal_year, fund_source, account_code, activity_name) DO UPDATE SET
				allocated_amount = EXCLUDED.allocated_amount,
				source_reference = COALESCE(EXCLUDED.source_reference, budget_plans.source_reference),
				updated_at = NOW()
		`, it.FiscalYear, it.FundSource, it.AccountCode, it.ActivityName, it.AllocatedAmount, it.SourceReference, createdBy)
		if err != nil {
			failed++
			errs = append(errs, fmt.Sprintf("baris %d (%s): %v", i+1, it.AccountCode, err))
			continue
		}
		inserted++
	}
	return inserted, failed, errs
}

// CreateBudgetPlan menambahkan pos anggaran RKAS baru.
func (r *Repository) CreateBudgetPlan(ctx context.Context, createdBy string, in BudgetPlan) (BudgetPlan, error) {
	if r.pool == nil {
		return BudgetPlan{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	if in.Status == "" {
		in.Status = "DRAFT"
	}
	in.CreatedBy = &createdBy
	in.RemainingAmount = in.AllocatedAmount
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO budget_plans (fiscal_year, fund_source, account_code, activity_name, allocated_amount, status, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7::uuid)
		RETURNING id::text
	`, in.FiscalYear, in.FundSource, in.AccountCode, in.ActivityName, in.AllocatedAmount, in.Status, createdBy).Scan(&in.ID)
	if err != nil {
		return BudgetPlan{}, fmt.Errorf("gagal menyimpan pos anggaran RKAS: %w", err)
	}
	return in, nil
}

// UpdateBudgetPlan memperbarui pos anggaran RKAS.
func (r *Repository) UpdateBudgetPlan(ctx context.Context, id string, in BudgetPlan) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE budget_plans
		SET fund_source = COALESCE(NULLIF($1, ''), fund_source),
		    account_code = COALESCE(NULLIF($2, ''), account_code),
		    activity_name = COALESCE(NULLIF($3, ''), activity_name),
		    allocated_amount = CASE WHEN $4 > 0 THEN $4 ELSE allocated_amount END,
		    status = COALESCE(NULLIF($5, ''), status)
		WHERE id = $6::uuid
	`, in.FundSource, in.AccountCode, in.ActivityName, in.AllocatedAmount, in.Status, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui pos anggaran RKAS: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrBudgetNotFound
	}
	return nil
}

// DeleteBudgetPlan menghapus satu pos anggaran RKAS.
func (r *Repository) DeleteBudgetPlan(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM budget_plans WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus pos anggaran RKAS: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrBudgetNotFound
	}
	return nil
}
