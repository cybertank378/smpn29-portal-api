package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

// BulkStudentInput adalah satu baris import massal siswa.
type BulkStudentInput struct {
	UserID         string  `json:"userId"`
	NIS            string  `json:"nis"`
	NISN           *string `json:"nisn,omitempty"`
	Gender         string  `json:"gender"` // L | P
	CurrentClassID *string `json:"currentClassId,omitempty"`
	Status         string  `json:"status,omitempty"`
}

// BulkStaffInput adalah satu baris import massal GTK/pegawai.
type BulkStaffInput struct {
	UserID           string  `json:"userId"`
	NIP              *string `json:"nip,omitempty"`
	NUPTK            *string `json:"nuptk,omitempty"`
	EmploymentStatus string  `json:"employmentStatus"`
	PositionTitle    *string `json:"positionTitle,omitempty"`
}

// BulkInsertStudents memasukkan data siswa massal dengan pgx.Batch idempoten pada NIS.
func (r *Repository) BulkInsertStudents(ctx context.Context, rows []BulkStudentInput) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	qCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	batch := &pgx.Batch{}
	for _, s := range rows {
		status := s.Status
		if status == "" {
			status = "ACTIVE"
		}
		classID := ""
		if s.CurrentClassID != nil {
			classID = *s.CurrentClassID
		}
		batch.Queue(`
			INSERT INTO student_profiles (user_id, nis, nisn, gender, current_class_id, status)
			VALUES ($1::uuid, $2, $3, $4, NULLIF($5, '')::uuid, $6)
			ON CONFLICT (nis) DO UPDATE SET
				nisn             = COALESCE(EXCLUDED.nisn, student_profiles.nisn),
				gender           = EXCLUDED.gender,
				current_class_id = COALESCE(EXCLUDED.current_class_id, student_profiles.current_class_id),
				status           = EXCLUDED.status,
				updated_at       = NOW()
		`, s.UserID, s.NIS, s.NISN, s.Gender, classID, status)
	}

	br := r.pool.SendBatch(qCtx, batch)
	defer func() {
		_ = br.Close()
	}()
	inserted := 0
	for range rows {
		if _, err := br.Exec(); err != nil {
			return inserted, fmt.Errorf("gagal eksekusi batch siswa: %w", err)
		}
		inserted++
	}
	return inserted, nil
}

// BulkInsertStaff memasukkan data GTK massal dengan pgx.Batch idempoten pada user_id.
func (r *Repository) BulkInsertStaff(ctx context.Context, rows []BulkStaffInput) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	qCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	batch := &pgx.Batch{}
	for _, st := range rows {
		emp := st.EmploymentStatus
		if emp == "" {
			emp = "PNS"
		}
		batch.Queue(`
			INSERT INTO staff_profiles (user_id, nip, nuptk, employment_status, position_title)
			VALUES ($1::uuid, $2, $3, $4, $5)
			ON CONFLICT (user_id) DO UPDATE SET
				nip               = COALESCE(EXCLUDED.nip, staff_profiles.nip),
				nuptk             = COALESCE(EXCLUDED.nuptk, staff_profiles.nuptk),
				employment_status = EXCLUDED.employment_status,
				position_title    = COALESCE(EXCLUDED.position_title, staff_profiles.position_title),
				updated_at        = NOW()
		`, st.UserID, st.NIP, st.NUPTK, emp, st.PositionTitle)
	}

	br := r.pool.SendBatch(qCtx, batch)
	defer func() {
		_ = br.Close()
	}()
	inserted := 0
	for range rows {
		if _, err := br.Exec(); err != nil {
			return inserted, fmt.Errorf("gagal eksekusi batch GTK: %w", err)
		}
		inserted++
	}
	return inserted, nil
}

// BulkInsertBooks memasukkan katalog buku massal dengan pgx.Batch idempoten pada ISBN.
func (r *Repository) BulkInsertBooks(ctx context.Context, rows []domain.CreateBookInput) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	qCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	batch := &pgx.Batch{}
	for _, b := range rows {
		batch.Queue(`
			INSERT INTO library_books (isbn, title, author, category, shelf_location, total_copies, available_copies)
			VALUES ($1, $2, $3, $4, $5, $6, $6)
			ON CONFLICT (isbn) DO UPDATE SET
				title            = EXCLUDED.title,
				author           = COALESCE(EXCLUDED.author, library_books.author),
				category         = COALESCE(EXCLUDED.category, library_books.category),
				shelf_location   = COALESCE(EXCLUDED.shelf_location, library_books.shelf_location),
				total_copies     = EXCLUDED.total_copies,
				available_copies = EXCLUDED.total_copies,
				updated_at       = NOW()
		`, b.ISBN, b.Title, b.Author, b.Category, b.ShelfLocation, b.TotalCopies)
	}

	br := r.pool.SendBatch(qCtx, batch)
	defer func() {
		_ = br.Close()
	}()
	inserted := 0
	for range rows {
		if _, err := br.Exec(); err != nil {
			return inserted, fmt.Errorf("gagal eksekusi batch buku: %w", err)
		}
		inserted++
	}
	return inserted, nil
}
