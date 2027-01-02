package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

var (
	ErrIncomingLetterDuplicate = errors.New("nomor agenda surat masuk sudah terdaftar")
	ErrIncomingLetterNotFound  = errors.New("surat masuk tidak ditemukan")
	ErrDispositionNotFound     = errors.New("disposisi tidak ditemukan")
	ErrDispositionForbidden    = errors.New("anda bukan penerima disposisi ini")
)

// IncomingLetter merepresentasikan satu entri buku agenda surat masuk.
type IncomingLetter struct {
	ID           string  `json:"id"`
	AgendaNumber string  `json:"agendaNumber"`
	LetterNumber string  `json:"letterNumber"`
	Sender       string  `json:"sender"`
	Subject      string  `json:"subject"`
	ReceivedDate string  `json:"receivedDate"`
	LetterDate   *string `json:"letterDate,omitempty"`
	Urgency      string  `json:"urgency"`
	FileKey      *string `json:"fileKey,omitempty"`
	Status       string  `json:"status"`
	RecordedBy   *string `json:"recordedBy,omitempty"`
}

// LetterDisposition merepresentasikan instruksi disposisi surat masuk ke Wakasek/Staf.
type LetterDisposition struct {
	ID               string  `json:"id"`
	IncomingLetterID string  `json:"incomingLetterId"`
	FromUserID       string  `json:"fromUserId"`
	ToUserID         string  `json:"toUserId"`
	ToUserName       *string `json:"toUserName,omitempty"`
	Instruction      string  `json:"instruction"`
	DueDate          *string `json:"dueDate,omitempty"`
	Status           string  `json:"status"`
	CompletedAt      *string `json:"completedAt,omitempty"`
}

// ListIncomingLetters memuat buku agenda surat masuk berpaginasi.
func (r *Repository) ListIncomingLetters(ctx context.Context, status, urgency, search string, p domain.Pagination) ([]IncomingLetter, int, error) {
	if r.pool == nil {
		return nil, 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	st := strings.ToUpper(strings.TrimSpace(status))
	ur := strings.ToUpper(strings.TrimSpace(urgency))
	sq := strings.TrimSpace(search)

	var total int
	if err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*)
		FROM incoming_letters
		WHERE ($1 = '' OR status = $1)
		  AND ($2 = '' OR urgency = $2)
		  AND ($3 = '' OR agenda_number ILIKE '%' || $3 || '%' OR letter_number ILIKE '%' || $3 || '%' OR sender ILIKE '%' || $3 || '%' OR subject ILIKE '%' || $3 || '%')
	`, st, ur, sq).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung surat masuk: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, agenda_number, letter_number, sender, subject, received_date::text,
		       letter_date::text, urgency, file_key, status, recorded_by::text
		FROM incoming_letters
		WHERE ($1 = '' OR status = $1)
		  AND ($2 = '' OR urgency = $2)
		  AND ($3 = '' OR agenda_number ILIKE '%' || $3 || '%' OR letter_number ILIKE '%' || $3 || '%' OR sender ILIKE '%' || $3 || '%' OR subject ILIKE '%' || $3 || '%')
		ORDER BY received_date DESC, created_at DESC
		LIMIT $4 OFFSET $5
	`, st, ur, sq, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat surat masuk: %w", err)
	}
	defer rows.Close()

	items := make([]IncomingLetter, 0)
	for rows.Next() {
		var l IncomingLetter
		if scanErr := rows.Scan(&l.ID, &l.AgendaNumber, &l.LetterNumber, &l.Sender, &l.Subject, &l.ReceivedDate,
			&l.LetterDate, &l.Urgency, &l.FileKey, &l.Status, &l.RecordedBy); scanErr != nil {
			return nil, 0, fmt.Errorf("gagal memindai surat masuk: %w", scanErr)
		}
		items = append(items, l)
	}
	return items, total, rows.Err()
}

// CreateIncomingLetter mencatat surat masuk baru.
func (r *Repository) CreateIncomingLetter(ctx context.Context, recordedBy string, in IncomingLetter) (IncomingLetter, error) {
	if r.pool == nil {
		return IncomingLetter{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	if in.Urgency == "" {
		in.Urgency = "NORMAL"
	}
	in.Status = "RECEIVED"
	in.RecordedBy = &recordedBy
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO incoming_letters (agenda_number, letter_number, sender, subject, received_date, letter_date, urgency, file_key, status, recorded_by)
		VALUES ($1, $2, $3, $4, $5::date, NULLIF($6, '')::date, $7, $8, 'RECEIVED', $9::uuid)
		RETURNING id::text
	`, in.AgendaNumber, in.LetterNumber, in.Sender, in.Subject, in.ReceivedDate,
		nullableStr(in.LetterDate), in.Urgency, in.FileKey, recordedBy,
	).Scan(&in.ID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return IncomingLetter{}, ErrIncomingLetterDuplicate
		}
		return IncomingLetter{}, fmt.Errorf("gagal menyimpan surat masuk: %w", err)
	}
	return in, nil
}

// UpdateIncomingLetter memperbarui data surat masuk.
func (r *Repository) UpdateIncomingLetter(ctx context.Context, id string, in IncomingLetter) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `
		UPDATE incoming_letters
		SET letter_number = COALESCE(NULLIF($1, ''), letter_number),
		    sender = COALESCE(NULLIF($2, ''), sender),
		    subject = COALESCE(NULLIF($3, ''), subject),
		    urgency = COALESCE(NULLIF($4, ''), urgency),
		    file_key = COALESCE($5, file_key),
		    status = COALESCE(NULLIF($6, ''), status)
		WHERE id = $7::uuid
	`, in.LetterNumber, in.Sender, in.Subject, in.Urgency, in.FileKey, in.Status, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui surat masuk: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrIncomingLetterNotFound
	}
	return nil
}

// DeleteIncomingLetter menghapus surat masuk beserta disposisinya (ON DELETE CASCADE).
func (r *Repository) DeleteIncomingLetter(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tag, err := r.pool.Exec(qCtx, `DELETE FROM incoming_letters WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus surat masuk: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrIncomingLetterNotFound
	}
	return nil
}

// ListLetterDispositions memuat riwayat disposisi satu surat masuk.
func (r *Repository) ListLetterDispositions(ctx context.Context, incomingLetterID string) ([]LetterDisposition, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT ld.id::text, ld.incoming_letter_id::text, ld.from_user_id::text,
		       ld.to_user_id::text, u.full_name, ld.instruction,
		       ld.due_date::text, ld.status, ld.completed_at::text
		FROM letter_dispositions ld
		INNER JOIN users u ON u.id = ld.to_user_id
		WHERE ld.incoming_letter_id = $1::uuid
		ORDER BY ld.created_at DESC
	`, incomingLetterID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat riwayat disposisi: %w", err)
	}
	defer rows.Close()

	items := make([]LetterDisposition, 0)
	for rows.Next() {
		var d LetterDisposition
		if scanErr := rows.Scan(&d.ID, &d.IncomingLetterID, &d.FromUserID,
			&d.ToUserID, &d.ToUserName, &d.Instruction,
			&d.DueDate, &d.Status, &d.CompletedAt); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai disposisi: %w", scanErr)
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

// CreateLetterDisposition menyimpan disposisi baru dan mengubah status surat masuk menjadi DISPOSED dalam 1 transaksi DB.
func (r *Repository) CreateLetterDisposition(ctx context.Context, fromUserID, incomingLetterID string, in LetterDisposition) (LetterDisposition, error) {
	if r.pool == nil {
		return LetterDisposition{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return LetterDisposition{}, fmt.Errorf("gagal memulai transaksi disposisi: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	tag, err := tx.Exec(qCtx, `UPDATE incoming_letters SET status = 'DISPOSED' WHERE id = $1::uuid`, incomingLetterID)
	if err != nil {
		return LetterDisposition{}, fmt.Errorf("gagal memperbarui status surat masuk: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return LetterDisposition{}, ErrIncomingLetterNotFound
	}

	in.IncomingLetterID = incomingLetterID
	in.FromUserID = fromUserID
	in.Status = "PENDING"
	err = tx.QueryRow(qCtx, `
		INSERT INTO letter_dispositions (incoming_letter_id, from_user_id, to_user_id, instruction, due_date, status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, NULLIF($5, '')::date, 'PENDING')
		RETURNING id::text
	`, incomingLetterID, fromUserID, in.ToUserID, in.Instruction, nullableStr(in.DueDate)).Scan(&in.ID)
	if err != nil {
		return LetterDisposition{}, fmt.Errorf("gagal menyimpan disposisi: %w", err)
	}

	if err := tx.Commit(qCtx); err != nil {
		return LetterDisposition{}, fmt.Errorf("gagal commit disposisi: %w", err)
	}
	return in, nil
}

// UpdateDispositionStatus memperbarui status disposisi oleh penerima (to_user_id) atau TU (bypassScope = true).
func (r *Repository) UpdateDispositionStatus(ctx context.Context, id, actorUserID string, bypassScope bool, status string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var toUserID string
	if err := r.pool.QueryRow(qCtx, `SELECT to_user_id::text FROM letter_dispositions WHERE id = $1::uuid`, id).Scan(&toUserID); err != nil {
		return ErrDispositionNotFound
	}
	if !bypassScope && toUserID != actorUserID {
		return ErrDispositionForbidden
	}

	_, err := r.pool.Exec(qCtx, `
		UPDATE letter_dispositions
		SET status = $1,
		    completed_at = CASE WHEN $1 = 'COMPLETED' THEN NOW() ELSE completed_at END
		WHERE id = $2::uuid
	`, status, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui status disposisi: %w", err)
	}
	return nil
}
