package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

func (r *Repository) ListPublicArticles(ctx context.Context, category string, p domain.Pagination) ([]domain.ArticleSummary, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*) FROM articles WHERE status = 'PUBLISHED' AND ($1 = '' OR category = $1)
	`, category).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung artikel publik: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, slug, title, excerpt, cover_image_key, category, published_at
		FROM articles
		WHERE status = 'PUBLISHED' AND ($1 = '' OR category = $1)
		ORDER BY published_at DESC NULLS LAST, created_at DESC
		LIMIT $2 OFFSET $3
	`, category, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat artikel publik: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ArticleSummary, 0)
	for rows.Next() {
		var a domain.ArticleSummary
		if err := rows.Scan(&a.ID, &a.Slug, &a.Title, &a.Excerpt, &a.CoverImageKey, &a.Category, &a.PublishedAt); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris artikel: %w", err)
		}
		items = append(items, a)
	}
	return items, total, rows.Err()
}

func (r *Repository) GetArticleBySlug(ctx context.Context, slug string) (domain.ArticleDetail, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var a domain.ArticleDetail
	err := r.pool.QueryRow(qCtx, `
		SELECT id::text, slug, title, excerpt, cover_image_key, category, published_at, content, status
		FROM articles
		WHERE slug = $1 AND status = 'PUBLISHED'
	`, slug).Scan(&a.ID, &a.Slug, &a.Title, &a.Excerpt, &a.CoverImageKey, &a.Category, &a.PublishedAt, &a.Content, &a.Status)
	if err != nil {
		return domain.ArticleDetail{}, fmt.Errorf("artikel tidak ditemukan: %w", err)
	}
	return a, nil
}

func (r *Repository) ListPublicAnnouncements(ctx context.Context, p domain.Pagination) ([]domain.Announcement, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*) FROM announcements
		WHERE target_audience = 'ALL' AND starts_at <= NOW() AND (ends_at IS NULL OR ends_at >= NOW())
	`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung pengumuman: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, title, content, is_pinned, starts_at
		FROM announcements
		WHERE target_audience = 'ALL' AND starts_at <= NOW() AND (ends_at IS NULL OR ends_at >= NOW())
		ORDER BY is_pinned DESC, starts_at DESC
		LIMIT $1 OFFSET $2
	`, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat pengumuman publik: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Announcement, 0)
	for rows.Next() {
		var ann domain.Announcement
		if err := rows.Scan(&ann.ID, &ann.Title, &ann.Content, &ann.IsPinned, &ann.StartsAt); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris pengumuman: %w", err)
		}
		items = append(items, ann)
	}
	return items, total, rows.Err()
}

func (r *Repository) VerifyLetterByQRToken(ctx context.Context, qrToken string) (domain.LetterVerification, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var v domain.LetterVerification
	err := r.pool.QueryRow(qCtx, `
		SELECT letter_number, category, subject, status, issued_at
		FROM letters
		WHERE qr_token = $1
	`, qrToken).Scan(&v.LetterNumber, &v.Category, &v.Subject, &v.Status, &v.IssuedAt)
	if err != nil {
		return domain.LetterVerification{}, fmt.Errorf("surat dengan QR token tidak ditemukan: %w", err)
	}
	v.Valid = v.Status == "ISSUED"
	return v, nil
}

func (r *Repository) CreateArticle(ctx context.Context, authorID string, input domain.CreateArticleInput) (domain.ArticleDetail, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var publishedAt *time.Time
	if input.Status == "PUBLISHED" {
		now := time.Now()
		publishedAt = &now
	}

	var out domain.ArticleDetail
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO articles (slug, title, excerpt, content, cover_image_key, category, author_id, status, published_at)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, '')::uuid, $8, $9)
		RETURNING id::text, slug, title, excerpt, cover_image_key, category, published_at, content, status
	`, input.Slug, input.Title, input.Excerpt, input.Content, input.CoverImageKey, input.Category, authorID, input.Status, publishedAt).Scan(
		&out.ID, &out.Slug, &out.Title, &out.Excerpt, &out.CoverImageKey, &out.Category, &out.PublishedAt, &out.Content, &out.Status,
	)
	if err != nil {
		return domain.ArticleDetail{}, fmt.Errorf("gagal menyimpan artikel: %w", err)
	}
	return out, nil
}

func (r *Repository) DeleteArticle(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	_, err := r.pool.Exec(qCtx, `DELETE FROM articles WHERE id = $1::uuid`, id)
	return err
}

func (r *Repository) CreateBanner(ctx context.Context, input domain.CreateBannerInput) (domain.HeroBanner, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var out domain.HeroBanner
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO hero_banners (title, subtitle, image_key, cta_label, cta_url, display_order)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, title, subtitle, image_key, cta_label, cta_url, display_order
	`, input.Title, input.Subtitle, input.ImageKey, input.CTALabel, input.CTAURL, input.DisplayOrder).Scan(
		&out.ID, &out.Title, &out.Subtitle, &out.ImageKey, &out.CTALabel, &out.CTAURL, &out.DisplayOrder,
	)
	if err != nil {
		return domain.HeroBanner{}, fmt.Errorf("gagal menyimpan hero banner: %w", err)
	}
	return out, nil
}

func (r *Repository) DeleteBanner(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	_, err := r.pool.Exec(qCtx, `DELETE FROM hero_banners WHERE id = $1::uuid`, id)
	return err
}

func (r *Repository) CreateAnnouncement(ctx context.Context, createdBy string, input domain.CreateAnnouncementInput) (domain.Announcement, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var out domain.Announcement
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO announcements (title, content, target_audience, is_pinned, created_by)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid)
		RETURNING id::text, title, content, is_pinned, starts_at
	`, input.Title, input.Content, input.TargetAudience, input.IsPinned, createdBy).Scan(
		&out.ID, &out.Title, &out.Content, &out.IsPinned, &out.StartsAt,
	)
	if err != nil {
		return domain.Announcement{}, fmt.Errorf("gagal menyimpan pengumuman: %w", err)
	}
	return out, nil
}

func (r *Repository) DeleteAnnouncement(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	_, err := r.pool.Exec(qCtx, `DELETE FROM announcements WHERE id = $1::uuid`, id)
	return err
}

func (r *Repository) ListAlumni(ctx context.Context, p domain.Pagination) ([]domain.AlumniRecord, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `SELECT COUNT(*) FROM alumni_records`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung alumni: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, full_name, graduation_year, current_school, occupation, is_verified
		FROM alumni_records
		ORDER BY graduation_year DESC, full_name ASC
		LIMIT $1 OFFSET $2
	`, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat daftar alumni: %w", err)
	}
	defer rows.Close()

	items := make([]domain.AlumniRecord, 0)
	for rows.Next() {
		var al domain.AlumniRecord
		if err := rows.Scan(&al.ID, &al.FullName, &al.GraduationYear, &al.CurrentSchool, &al.Occupation, &al.IsVerified); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris alumni: %w", err)
		}
		items = append(items, al)
	}
	return items, total, rows.Err()
}

func (r *Repository) CreateAlumni(ctx context.Context, rec domain.AlumniRecord) (domain.AlumniRecord, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	err := r.pool.QueryRow(qCtx, `
		INSERT INTO alumni_records (full_name, graduation_year, current_school, occupation, is_verified)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text
	`, rec.FullName, rec.GraduationYear, rec.CurrentSchool, rec.Occupation, rec.IsVerified).Scan(&rec.ID)
	if err != nil {
		return domain.AlumniRecord{}, fmt.Errorf("gagal menyimpan data alumni: %w", err)
	}
	return rec, nil
}

func (r *Repository) ListFeedbacks(ctx context.Context, status string, p domain.Pagination) ([]domain.PublicFeedbackRecord, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*) FROM public_feedbacks WHERE ($1 = '' OR status = $1)
	`, status).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung pengaduan publik: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, category, subject, status, created_at
		FROM public_feedbacks
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, status, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat pengaduan publik: %w", err)
	}
	defer rows.Close()

	items := make([]domain.PublicFeedbackRecord, 0)
	for rows.Next() {
		var f domain.PublicFeedbackRecord
		if err := rows.Scan(&f.ID, &f.Category, &f.Subject, &f.Status, &f.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris pengaduan: %w", err)
		}
		items = append(items, f)
	}
	return items, total, rows.Err()
}

func (r *Repository) UpdateFeedbackStatus(ctx context.Context, id, handlerID, status, note string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	_, err := r.pool.Exec(qCtx, `
		UPDATE public_feedbacks
		SET status = $1, handled_by = NULLIF($2, '')::uuid, response_note = NULLIF($3, ''), updated_at = NOW()
		WHERE id = $4::uuid
	`, status, handlerID, note, id)
	return err
}

func (r *Repository) UpdateTicketStatus(ctx context.Context, id, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	_, err := r.pool.Exec(qCtx, `
		UPDATE facility_tickets
		SET status = $1, resolved_at = CASE WHEN $1 IN ('RESOLVED', 'CLOSED') THEN NOW() ELSE resolved_at END, updated_at = NOW()
		WHERE id = $2::uuid
	`, status, id)
	return err
}

func (r *Repository) HasRoomBookingConflict(ctx context.Context, input domain.CreateBookingInput) (bool, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	var exists bool
	err := r.pool.QueryRow(qCtx, `
		SELECT EXISTS (
			SELECT 1 FROM room_bookings
			WHERE room_name = $1
			  AND status IN ('PENDING', 'APPROVED')
			  AND start_at < $3
			  AND end_at > $2
		)
	`, input.RoomName, input.StartAt, input.EndAt).Scan(&exists)
	return exists, err
}

func (r *Repository) CreateBook(ctx context.Context, input domain.CreateBookInput) (domain.LibraryBook, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var b domain.LibraryBook
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO library_books (isbn, title, author, category, shelf_location, total_copies, available_copies)
		VALUES ($1, $2, $3, $4, $5, $6, $6)
		RETURNING id::text, isbn, title, author, category, shelf_location, total_copies, available_copies
	`, input.ISBN, input.Title, input.Author, input.Category, input.ShelfLocation, input.TotalCopies).Scan(
		&b.ID, &b.ISBN, &b.Title, &b.Author, &b.Category, &b.ShelfLocation, &b.TotalCopies, &b.AvailableCopies,
	)
	if err != nil {
		return domain.LibraryBook{}, fmt.Errorf("gagal menambahkan buku: %w", err)
	}
	return b, nil
}

func (r *Repository) CreateLoan(ctx context.Context, processedBy string, input domain.CreateLoanInput) (domain.LibraryLoan, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var loan domain.LibraryLoan
	err := r.pool.QueryRow(qCtx, `
		WITH dec AS (
			UPDATE library_books
			SET available_copies = available_copies - 1, updated_at = NOW()
			WHERE id = $1::uuid AND available_copies > 0
			RETURNING id, title
		), ins AS (
			INSERT INTO library_loans (book_id, borrower_user_id, processed_by, due_at)
			SELECT id, $2::uuid, NULLIF($3, '')::uuid, $4 FROM dec
			RETURNING id, book_id, borrowed_at, due_at, returned_at, status, fine_amount
		)
		SELECT ins.id::text, ins.book_id::text, dec.title, ins.borrowed_at, ins.due_at, ins.returned_at, ins.status, ins.fine_amount
		FROM ins INNER JOIN dec ON dec.id = ins.book_id
	`, input.BookID, input.BorrowerUserID, processedBy, input.DueAt).Scan(
		&loan.ID, &loan.BookID, &loan.BookTitle, &loan.BorrowedAt, &loan.DueAt, &loan.ReturnedAt, &loan.Status, &loan.FineAmount,
	)
	if err != nil {
		return domain.LibraryLoan{}, fmt.Errorf("gagal memproses peminjaman buku (stok mungkin habis): %w", err)
	}
	return loan, nil
}

func (r *Repository) ReturnLoan(ctx context.Context, loanID string) (domain.LibraryLoan, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var loan domain.LibraryLoan
	err := r.pool.QueryRow(qCtx, `
		WITH upd AS (
			UPDATE library_loans
			SET returned_at = NOW(),
			    status = 'RETURNED',
			    fine_amount = GREATEST(0, (CURRENT_DATE - due_at::date) * 1000),
			    updated_at = NOW()
			WHERE id = $1::uuid AND status IN ('BORROWED', 'OVERDUE')
			RETURNING id, book_id, borrowed_at, due_at, returned_at, status, fine_amount
		), inc AS (
			UPDATE library_books
			SET available_copies = LEAST(total_copies, available_copies + 1), updated_at = NOW()
			FROM upd
			WHERE library_books.id = upd.book_id
			RETURNING library_books.id, library_books.title
		)
		SELECT upd.id::text, upd.book_id::text, inc.title, upd.borrowed_at, upd.due_at, upd.returned_at, upd.status, upd.fine_amount
		FROM upd INNER JOIN inc ON inc.id = upd.book_id
	`, loanID).Scan(
		&loan.ID, &loan.BookID, &loan.BookTitle, &loan.BorrowedAt, &loan.DueAt, &loan.ReturnedAt, &loan.Status, &loan.FineAmount,
	)
	if err != nil {
		return domain.LibraryLoan{}, fmt.Errorf("gagal memproses pengembalian buku: %w", err)
	}
	return loan, nil
}
