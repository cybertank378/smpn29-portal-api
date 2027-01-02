package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrSPJRequired        = errors.New("minimal harus ada 1 dokumen SPJ terlampir sebelum verifikasi")
	ErrSPJNotFound        = errors.New("dokumen SPJ tidak ditemukan")
	ErrSPJForbidden       = errors.New("anda tidak memiliki izin mengakses dokumen SPJ ini")
	ErrSPJAlreadyVerified = errors.New("dokumen SPJ tidak dapat dihapus karena status pengajuan sudah SPJ_VERIFIED")
)

// SPJDocument merepresentasikan dokumen bukti SPJ lokal yang terlampir pada pengajuan dana.
type SPJDocument struct {
	ID             string  `json:"id"`
	DisbursementID string  `json:"disbursementId"`
	DocType        string  `json:"docType"`
	Title          string  `json:"title"`
	FileKey        string  `json:"fileKey"`
	UploadedBy     *string `json:"uploadedBy,omitempty"`
	CreatedAt      *string `json:"createdAt,omitempty"`
}

// ListSPJDocuments memuat daftar dokumen SPJ untuk suatu pengajuan dana.
func (r *Repository) ListSPJDocuments(ctx context.Context, disbursementID string) ([]SPJDocument, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, disbursement_id::text, doc_type, title, file_key, uploaded_by::text, created_at::text
		FROM spj_documents
		WHERE disbursement_id = $1::uuid
		ORDER BY created_at DESC
	`, disbursementID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat dokumen SPJ: %w", err)
	}
	defer rows.Close()

	items := make([]SPJDocument, 0)
	for rows.Next() {
		var d SPJDocument
		if scanErr := rows.Scan(&d.ID, &d.DisbursementID, &d.DocType, &d.Title, &d.FileKey, &d.UploadedBy, &d.CreatedAt); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai dokumen SPJ: %w", scanErr)
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

// CreateSPJDocument melampirkan dokumen SPJ oleh pengusul (requester_user_id) atau Bendahara (bypassScope = true).
func (r *Repository) CreateSPJDocument(ctx context.Context, disbursementID, actorID string, bypassScope bool, in SPJDocument) (SPJDocument, error) {
	if r.pool == nil {
		return SPJDocument{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var requesterID string
	if err := r.pool.QueryRow(qCtx, `
		SELECT requester_user_id::text FROM disbursement_requests WHERE id = $1::uuid
	`, disbursementID).Scan(&requesterID); err != nil {
		return SPJDocument{}, ErrDisbursementNotFound
	}
	if !bypassScope && requesterID != actorID {
		return SPJDocument{}, ErrSPJForbidden
	}

	in.DisbursementID = disbursementID
	in.UploadedBy = &actorID
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO spj_documents (disbursement_id, doc_type, title, file_key, uploaded_by)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid)
		RETURNING id::text, created_at::text
	`, disbursementID, strings.ToUpper(strings.TrimSpace(in.DocType)), strings.TrimSpace(in.Title), strings.TrimSpace(in.FileKey), actorID).Scan(&in.ID, &in.CreatedAt)
	if err != nil {
		return SPJDocument{}, fmt.Errorf("gagal menyimpan dokumen SPJ: %w", err)
	}
	return in, nil
}

// DeleteSPJDocument menghapus dokumen SPJ oleh Bendahara atau uploader selama status belum SPJ_VERIFIED.
func (r *Repository) DeleteSPJDocument(ctx context.Context, docID, actorID string, bypassScope bool) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var uploadedBy, status string
	if err := r.pool.QueryRow(qCtx, `
		SELECT COALESCE(sd.uploaded_by::text, ''), dr.status
		FROM spj_documents sd
		INNER JOIN disbursement_requests dr ON dr.id = sd.disbursement_id
		WHERE sd.id = $1::uuid
	`, docID).Scan(&uploadedBy, &status); err != nil {
		return ErrSPJNotFound
	}
	if !bypassScope && uploadedBy != actorID {
		return ErrSPJForbidden
	}
	if status == "SPJ_VERIFIED" {
		return ErrSPJAlreadyVerified
	}

	if _, err := r.pool.Exec(qCtx, `DELETE FROM spj_documents WHERE id = $1::uuid`, docID); err != nil {
		return fmt.Errorf("gagal menghapus dokumen SPJ: %w", err)
	}
	return nil
}

// VerifyDisbursementSPJ memverifikasi kelengkapan berkas SPJ dan mengubah status menjadi SPJ_VERIFIED.
func (r *Repository) VerifyDisbursementSPJ(ctx context.Context, disbursementID string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi verifikasi SPJ: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	var status string
	if err := tx.QueryRow(qCtx, `SELECT status FROM disbursement_requests WHERE id = $1::uuid FOR UPDATE`, disbursementID).Scan(&status); err != nil {
		return ErrDisbursementNotFound
	}
	if status != "DISBURSED" {
		return ErrDisbursementNotApproved
	}

	var count int
	if err := tx.QueryRow(qCtx, `SELECT COUNT(*) FROM spj_documents WHERE disbursement_id = $1::uuid`, disbursementID).Scan(&count); err != nil {
		return fmt.Errorf("gagal menghitung dokumen SPJ: %w", err)
	}
	if count == 0 {
		return ErrSPJRequired
	}

	if _, err := tx.Exec(qCtx, `UPDATE disbursement_requests SET status = 'SPJ_VERIFIED' WHERE id = $1::uuid`, disbursementID); err != nil {
		return fmt.Errorf("gagal memperbarui status SPJ_VERIFIED: %w", err)
	}
	return tx.Commit(qCtx)
}
