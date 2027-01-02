package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

var (
	ErrBudgetExceeded          = errors.New("pengeluaran melebihi sisa pagu anggaran RKAS")
	ErrTransactionNotFound     = errors.New("transaksi kas tidak ditemukan")
	ErrDisbursementNotFound    = errors.New("pengajuan dana tidak ditemukan")
	ErrDisbursementNotApproved = errors.New("hanya pengajuan berstatus APPROVED yang dapat dicairkan")
)

// CashTransaction merepresentasikan satu entri Buku Kas Umum (BKU).
type CashTransaction struct {
	ID              string  `json:"id"`
	BudgetPlanID    *string `json:"budgetPlanId,omitempty"`
	TransactionDate string  `json:"transactionDate"`
	TransactionType string  `json:"transactionType"`
	FundSource      string  `json:"fundSource"`
	Amount          int64   `json:"amount"`
	Description     string  `json:"description"`
	ReceiptNumber   *string `json:"receiptNumber,omitempty"`
	ReceiptFileKey  *string `json:"receiptFileKey,omitempty"`
	RecordedBy      *string `json:"recordedBy,omitempty"`
}

// DisbursementRequest merepresentasikan pengajuan & pencairan dana kegiatan.
type DisbursementRequest struct {
	ID              string  `json:"id"`
	BudgetPlanID    string  `json:"budgetPlanId"`
	RequesterUserID string  `json:"requesterUserId"`
	RequesterName   *string `json:"requesterName,omitempty"`
	Title           string  `json:"title"`
	Amount          int64   `json:"amount"`
	Purpose         string  `json:"purpose"`
	ProposalFileKey *string `json:"proposalFileKey,omitempty"`
	Status          string  `json:"status"`
	ApprovedBy      *string `json:"approvedBy,omitempty"`
	DisbursedAt     *string `json:"disbursedAt,omitempty"`
}

// ListCashTransactions memuat transaksi BKU berpaginasi dengan filter opsional.
func (r *Repository) ListCashTransactions(ctx context.Context, fiscalYear, month int, fundSource, txType string, p domain.Pagination) ([]CashTransaction, int, error) {
	if r.pool == nil {
		return nil, 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	fs := strings.ToUpper(strings.TrimSpace(fundSource))
	tt := strings.ToUpper(strings.TrimSpace(txType))

	var total int
	if err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*)
		FROM cash_transactions
		WHERE ($1 = 0 OR EXTRACT(YEAR FROM transaction_date)::int = $1)
		  AND ($2 = 0 OR EXTRACT(MONTH FROM transaction_date)::int = $2)
		  AND ($3 = '' OR fund_source = $3)
		  AND ($4 = '' OR transaction_type = $4)
	`, fiscalYear, month, fs, tt).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung transaksi BKU: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, budget_plan_id::text, transaction_date::text, transaction_type,
		       fund_source, amount, description, receipt_number, receipt_file_key, recorded_by::text
		FROM cash_transactions
		WHERE ($1 = 0 OR EXTRACT(YEAR FROM transaction_date)::int = $1)
		  AND ($2 = 0 OR EXTRACT(MONTH FROM transaction_date)::int = $2)
		  AND ($3 = '' OR fund_source = $3)
		  AND ($4 = '' OR transaction_type = $4)
		ORDER BY transaction_date DESC, created_at DESC
		LIMIT $5 OFFSET $6
	`, fiscalYear, month, fs, tt, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat transaksi BKU: %w", err)
	}
	defer rows.Close()

	items := make([]CashTransaction, 0)
	for rows.Next() {
		var ct CashTransaction
		if scanErr := rows.Scan(
			&ct.ID, &ct.BudgetPlanID, &ct.TransactionDate, &ct.TransactionType,
			&ct.FundSource, &ct.Amount, &ct.Description, &ct.ReceiptNumber, &ct.ReceiptFileKey, &ct.RecordedBy,
		); scanErr != nil {
			return nil, 0, fmt.Errorf("gagal memindai transaksi BKU: %w", scanErr)
		}
		items = append(items, ct)
	}
	return items, total, rows.Err()
}

// CreateCashTransaction mencatat transaksi INCOME atau EXPENSE sambil menjaga sisa pagu RKAS bila EXPENSE tertaut ke budget_plan_id.
func (r *Repository) CreateCashTransaction(ctx context.Context, recordedBy string, in CashTransaction) (CashTransaction, error) {
	if r.pool == nil {
		return CashTransaction{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return CashTransaction{}, fmt.Errorf("gagal memulai transaksi BKU: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	budgetID := nullableStr(in.BudgetPlanID)
	if in.TransactionType == "EXPENSE" && budgetID != "" {
		var allocated, realized int64
		if err := tx.QueryRow(qCtx, `
			SELECT bp.allocated_amount,
			       COALESCE((SELECT SUM(amount) FROM cash_transactions WHERE budget_plan_id = bp.id AND transaction_type = 'EXPENSE'), 0)
			FROM budget_plans bp
			WHERE bp.id = $1::uuid
			FOR UPDATE
		`, budgetID).Scan(&allocated, &realized); err != nil {
			return CashTransaction{}, ErrBudgetNotFound
		}
		if realized+in.Amount > allocated {
			return CashTransaction{}, ErrBudgetExceeded
		}
	}

	in.RecordedBy = &recordedBy
	err = tx.QueryRow(qCtx, `
		INSERT INTO cash_transactions (budget_plan_id, transaction_date, transaction_type, fund_source, amount, description, receipt_number, receipt_file_key, recorded_by)
		VALUES (NULLIF($1, '')::uuid, $2::date, $3, $4, $5, $6, $7, $8, $9::uuid)
		RETURNING id::text
	`, budgetID, in.TransactionDate, in.TransactionType, in.FundSource, in.Amount, in.Description,
		in.ReceiptNumber, in.ReceiptFileKey, recordedBy,
	).Scan(&in.ID)
	if err != nil {
		return CashTransaction{}, fmt.Errorf("gagal menyimpan transaksi BKU: %w", err)
	}

	if err := tx.Commit(qCtx); err != nil {
		return CashTransaction{}, fmt.Errorf("gagal commit transaksi BKU: %w", err)
	}
	return in, nil
}

// UpdateCashTransaction memperbarui transaksi kas.
func (r *Repository) UpdateCashTransaction(ctx context.Context, id string, in CashTransaction) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE cash_transactions
		SET description = COALESCE(NULLIF($1, ''), description),
		    receipt_number = COALESCE($2, receipt_number),
		    receipt_file_key = COALESCE($3, receipt_file_key),
		    amount = CASE WHEN $4 > 0 THEN $4 ELSE amount END
		WHERE id = $5::uuid
	`, in.Description, in.ReceiptNumber, in.ReceiptFileKey, in.Amount, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui transaksi BKU: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTransactionNotFound
	}
	return nil
}

// DeleteCashTransaction menghapus transaksi kas.
func (r *Repository) DeleteCashTransaction(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM cash_transactions WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus transaksi BKU: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTransactionNotFound
	}
	return nil
}

// ListDisbursementRequests memuat pengajuan dana (semua untuk Bendahara/Kepsek, milik sendiri untuk pengusul).
func (r *Repository) ListDisbursementRequests(ctx context.Context, actorID string, canViewAll bool, status string) ([]DisbursementRequest, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT dr.id::text, dr.budget_plan_id::text, dr.requester_user_id::text, u.full_name,
		       dr.title, dr.amount, dr.purpose, dr.proposal_file_key, dr.status,
		       dr.approved_by::text, dr.disbursed_at::text
		FROM disbursement_requests dr
		INNER JOIN users u ON u.id = dr.requester_user_id
		WHERE ($1 = TRUE OR dr.requester_user_id = $2::uuid)
		  AND ($3 = '' OR dr.status = $3)
		ORDER BY dr.created_at DESC
	`, canViewAll, actorID, strings.ToUpper(strings.TrimSpace(status)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat pengajuan dana: %w", err)
	}
	defer rows.Close()

	items := make([]DisbursementRequest, 0)
	for rows.Next() {
		var d DisbursementRequest
		if scanErr := rows.Scan(
			&d.ID, &d.BudgetPlanID, &d.RequesterUserID, &d.RequesterName,
			&d.Title, &d.Amount, &d.Purpose, &d.ProposalFileKey, &d.Status,
			&d.ApprovedBy, &d.DisbursedAt,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai pengajuan dana: %w", scanErr)
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

// CreateDisbursementRequest menyimpan pengajuan pencairan dana baru.
func (r *Repository) CreateDisbursementRequest(ctx context.Context, requesterID string, in DisbursementRequest) (DisbursementRequest, error) {
	if r.pool == nil {
		return DisbursementRequest{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	in.RequesterUserID = requesterID
	in.Status = "PENDING"
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO disbursement_requests (budget_plan_id, requester_user_id, title, amount, purpose, proposal_file_key, status)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, 'PENDING')
		RETURNING id::text
	`, in.BudgetPlanID, requesterID, in.Title, in.Amount, in.Purpose, in.ProposalFileKey).Scan(&in.ID)
	if err != nil {
		return DisbursementRequest{}, fmt.Errorf("gagal menyimpan pengajuan dana: %w", err)
	}
	return in, nil
}

// ApproveDisbursementRequest menyetujui (APPROVED) atau menolak (REJECTED) pengajuan dana.
func (r *Repository) ApproveDisbursementRequest(ctx context.Context, id, approverID, status string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE disbursement_requests
		SET status = $1, approved_by = $2::uuid
		WHERE id = $3::uuid AND status = 'PENDING'
	`, status, approverID, id)
	if err != nil {
		return fmt.Errorf("gagal memproses persetujuan pengajuan dana: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDisbursementNotFound
	}
	return nil
}

// DisburseRequest mencairkan pengajuan APPROVED dan otomatis mencatat EXPENSE ke cash_transactions dalam 1 transaksi DB.
func (r *Repository) DisburseRequest(ctx context.Context, id, treasurerID string) (CashTransaction, error) {
	if r.pool == nil {
		return CashTransaction{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return CashTransaction{}, fmt.Errorf("gagal memulai transaksi pencairan dana: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	var budgetPlanID, title, status string
	var amount int64
	if err := tx.QueryRow(qCtx, `
		SELECT budget_plan_id::text, title, amount, status
		FROM disbursement_requests
		WHERE id = $1::uuid
		FOR UPDATE
	`, id).Scan(&budgetPlanID, &title, &amount, &status); err != nil {
		return CashTransaction{}, ErrDisbursementNotFound
	}
	if status != "APPROVED" {
		return CashTransaction{}, ErrDisbursementNotApproved
	}

	var fundSource string
	var allocated, realized int64
	if err := tx.QueryRow(qCtx, `
		SELECT bp.fund_source, bp.allocated_amount,
		       COALESCE((SELECT SUM(amount) FROM cash_transactions WHERE budget_plan_id = bp.id AND transaction_type = 'EXPENSE'), 0)
		FROM budget_plans bp
		WHERE bp.id = $1::uuid
		FOR UPDATE
	`, budgetPlanID).Scan(&fundSource, &allocated, &realized); err != nil {
		return CashTransaction{}, ErrBudgetNotFound
	}
	if realized+amount > allocated {
		return CashTransaction{}, ErrBudgetExceeded
	}

	if _, err := tx.Exec(qCtx, `
		UPDATE disbursement_requests
		SET status = 'DISBURSED', disbursed_at = NOW()
		WHERE id = $1::uuid
	`, id); err != nil {
		return CashTransaction{}, fmt.Errorf("gagal memperbarui status pencairan dana: %w", err)
	}

	var ct CashTransaction
	bpID := budgetPlanID
	ct.BudgetPlanID = &bpID
	ct.TransactionType = "EXPENSE"
	ct.FundSource = fundSource
	ct.Amount = amount
	ct.Description = "Pencairan dana: " + title
	ct.RecordedBy = &treasurerID
	if err := tx.QueryRow(qCtx, `
		INSERT INTO cash_transactions (budget_plan_id, transaction_date, transaction_type, fund_source, amount, description, recorded_by)
		VALUES ($1::uuid, CURRENT_DATE, 'EXPENSE', $2, $3, $4, $5::uuid)
		RETURNING id::text, transaction_date::text
	`, budgetPlanID, fundSource, amount, ct.Description, treasurerID).Scan(&ct.ID, &ct.TransactionDate); err != nil {
		return CashTransaction{}, fmt.Errorf("gagal mencatat transaksi pengeluaran BKU: %w", err)
	}

	if err := tx.Commit(qCtx); err != nil {
		return CashTransaction{}, fmt.Errorf("gagal commit pencairan dana: %w", err)
	}
	return ct, nil
}
