package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

const queryTimeout = 5 * time.Second

// Repository mengimplementasikan domain.OpsRepository dengan pgxpool (PgBouncer mode transaction).
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository membuat instance Repository ops-service baru.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// GetPublicHome memuat data beranda publik CMS.
func (r *Repository) GetPublicHome(ctx context.Context) (domain.PublicHomeData, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var data domain.PublicHomeData
	data.Banners = make([]domain.HeroBanner, 0)
	data.LatestNews = make([]domain.ArticleSummary, 0)
	data.Announcements = make([]domain.Announcement, 0)

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, title, subtitle, image_key, cta_label, cta_url, display_order
		FROM hero_banners
		WHERE is_active = TRUE
		ORDER BY display_order ASC, created_at DESC
		LIMIT 5
	`)
	if err != nil {
		return domain.PublicHomeData{}, fmt.Errorf("gagal memuat hero banner: %w", err)
	}
	for rows.Next() {
		var b domain.HeroBanner
		if err := rows.Scan(&b.ID, &b.Title, &b.Subtitle, &b.ImageKey, &b.CTALabel, &b.CTAURL, &b.DisplayOrder); err != nil {
			rows.Close()
			return domain.PublicHomeData{}, fmt.Errorf("gagal membaca hero banner: %w", err)
		}
		data.Banners = append(data.Banners, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return domain.PublicHomeData{}, fmt.Errorf("kesalahan iterasi hero banner: %w", err)
	}
	rows.Close()

	if err := r.pool.QueryRow(qCtx, `
		SELECT
			(SELECT COUNT(*) FROM student_profiles WHERE status = 'ACTIVE'),
			(SELECT COUNT(*) FROM staff_profiles),
			(SELECT COUNT(*) FROM classes),
			(SELECT COUNT(*) FROM extracurriculars WHERE is_active = TRUE)
	`).Scan(&data.Stats.ActiveStudents, &data.Stats.TotalStaff, &data.Stats.TotalClasses, &data.Stats.Extracurriculars); err != nil {
		return domain.PublicHomeData{}, fmt.Errorf("gagal memuat statistik sekolah: %w", err)
	}

	newsRows, err := r.pool.Query(qCtx, `
		SELECT id::text, slug, title, excerpt, cover_image_key, category, published_at
		FROM articles
		WHERE status = 'PUBLISHED'
		ORDER BY published_at DESC NULLS LAST, created_at DESC
		LIMIT 6
	`)
	if err != nil {
		return domain.PublicHomeData{}, fmt.Errorf("gagal memuat berita terbaru: %w", err)
	}
	for newsRows.Next() {
		var a domain.ArticleSummary
		if err := newsRows.Scan(&a.ID, &a.Slug, &a.Title, &a.Excerpt, &a.CoverImageKey, &a.Category, &a.PublishedAt); err != nil {
			newsRows.Close()
			return domain.PublicHomeData{}, fmt.Errorf("gagal membaca berita terbaru: %w", err)
		}
		data.LatestNews = append(data.LatestNews, a)
	}
	if err := newsRows.Err(); err != nil {
		newsRows.Close()
		return domain.PublicHomeData{}, fmt.Errorf("kesalahan iterasi berita terbaru: %w", err)
	}
	newsRows.Close()

	annRows, err := r.pool.Query(qCtx, `
		SELECT id::text, title, content, is_pinned, starts_at
		FROM announcements
		WHERE target_audience = 'ALL' AND starts_at <= NOW() AND (ends_at IS NULL OR ends_at >= NOW())
		ORDER BY is_pinned DESC, starts_at DESC
		LIMIT 5
	`)
	if err != nil {
		return domain.PublicHomeData{}, fmt.Errorf("gagal memuat pengumuman publik: %w", err)
	}
	for annRows.Next() {
		var ann domain.Announcement
		if err := annRows.Scan(&ann.ID, &ann.Title, &ann.Content, &ann.IsPinned, &ann.StartsAt); err != nil {
			annRows.Close()
			return domain.PublicHomeData{}, fmt.Errorf("gagal membaca pengumuman publik: %w", err)
		}
		data.Announcements = append(data.Announcements, ann)
	}
	if err := annRows.Err(); err != nil {
		annRows.Close()
		return domain.PublicHomeData{}, fmt.Errorf("kesalahan iterasi pengumuman publik: %w", err)
	}
	annRows.Close()

	return data, nil
}

// CreateFeedback menyimpan pengaduan publik.
func (r *Repository) CreateFeedback(ctx context.Context, input domain.PublicFeedbackInput) (domain.PublicFeedbackRecord, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var rec domain.PublicFeedbackRecord
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO public_feedbacks (sender_name, sender_email, sender_phone, category, subject, message)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, category, subject, status, created_at
	`, input.SenderName, input.SenderEmail, input.SenderPhone, input.Category, input.Subject, input.Message).Scan(
		&rec.ID, &rec.Category, &rec.Subject, &rec.Status, &rec.CreatedAt,
	)
	if err != nil {
		return domain.PublicFeedbackRecord{}, fmt.Errorf("gagal menyimpan pengaduan publik: %w", err)
	}
	return rec, nil
}

// ListStudents memuat data induk siswa (SIS) terpaginasi.
func (r *Repository) ListStudents(ctx context.Context, p domain.Pagination) ([]domain.StudentRecord, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `SELECT COUNT(*) FROM student_profiles`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung data siswa: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT sp.id::text, sp.nis, sp.nisn, u.full_name, sp.gender, c.name, sp.status
		FROM student_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		LEFT JOIN classes c ON c.id = sp.current_class_id
		ORDER BY u.full_name ASC
		LIMIT $1 OFFSET $2
	`, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat data siswa: %w", err)
	}
	defer rows.Close()

	items := make([]domain.StudentRecord, 0)
	for rows.Next() {
		var s domain.StudentRecord
		if err := rows.Scan(&s.ID, &s.NIS, &s.NISN, &s.FullName, &s.Gender, &s.ClassName, &s.Status); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris siswa: %w", err)
		}
		items = append(items, s)
	}
	return items, total, rows.Err()
}

// ListStaff memuat data kepegawaian GTK terpaginasi.
func (r *Repository) ListStaff(ctx context.Context, p domain.Pagination) ([]domain.StaffRecord, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `SELECT COUNT(*) FROM staff_profiles`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung data GTK: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT sp.id::text, sp.nip, sp.nuptk, u.full_name, sp.employment_status, sp.position_title
		FROM staff_profiles sp
		INNER JOIN users u ON u.id = sp.user_id
		ORDER BY u.full_name ASC
		LIMIT $1 OFFSET $2
	`, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat data GTK: %w", err)
	}
	defer rows.Close()

	items := make([]domain.StaffRecord, 0)
	for rows.Next() {
		var st domain.StaffRecord
		if err := rows.Scan(&st.ID, &st.NIP, &st.NUPTK, &st.FullName, &st.EmploymentStatus, &st.PositionTitle); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris GTK: %w", err)
		}
		items = append(items, st)
	}
	return items, total, rows.Err()
}

// ListLetters memuat daftar surat keluar/masuk terpaginasi.
func (r *Repository) ListLetters(ctx context.Context, p domain.Pagination) ([]domain.LetterRecord, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `SELECT COUNT(*) FROM letters`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung surat: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, letter_number, qr_token, category, subject, recipient, status, issued_at, created_at
		FROM letters
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat daftar surat: %w", err)
	}
	defer rows.Close()

	items := make([]domain.LetterRecord, 0)
	for rows.Next() {
		var l domain.LetterRecord
		if err := rows.Scan(&l.ID, &l.LetterNumber, &l.QRToken, &l.Category, &l.Subject, &l.Recipient, &l.Status, &l.IssuedAt, &l.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris surat: %w", err)
		}
		items = append(items, l)
	}
	return items, total, rows.Err()
}

// CreateLetter membuat surat baru dengan nomor otomatis dari sequence dan QR token acak.
func (r *Repository) CreateLetter(ctx context.Context, createdBy string, input domain.CreateLetterInput) (domain.LetterRecord, error) {
	qrToken, err := randomHex(16)
	if err != nil {
		return domain.LetterRecord{}, fmt.Errorf("gagal membuat QR token surat: %w", err)
	}

	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var seq int64
	if err := r.pool.QueryRow(qCtx, `SELECT nextval('letters_number_seq')`).Scan(&seq); err != nil {
		return domain.LetterRecord{}, fmt.Errorf("gagal mengambil nomor urut surat: %w", err)
	}
	now := time.Now()
	letterNumber := fmt.Sprintf("%03d/%s/SMPN29/%d", seq, input.Category, now.Year())

	var rec domain.LetterRecord
	err = r.pool.QueryRow(qCtx, `
		INSERT INTO letters (seq_number, letter_number, qr_token, category, subject, recipient, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7::uuid)
		RETURNING id::text, letter_number, qr_token, category, subject, recipient, status, issued_at, created_at
	`, seq, letterNumber, qrToken, input.Category, input.Subject, input.Recipient, createdBy).Scan(
		&rec.ID, &rec.LetterNumber, &rec.QRToken, &rec.Category, &rec.Subject, &rec.Recipient, &rec.Status, &rec.IssuedAt, &rec.CreatedAt,
	)
	if err != nil {
		return domain.LetterRecord{}, fmt.Errorf("gagal menyimpan surat: %w", err)
	}
	return rec, nil
}

// ListAssets memuat inventaris aset/lab CBT terpaginasi.
func (r *Repository) ListAssets(ctx context.Context, p domain.Pagination) ([]domain.AssetRecord, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `SELECT COUNT(*) FROM assets`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung aset: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, asset_code, name, category, location, condition, notes
		FROM assets
		ORDER BY asset_code ASC
		LIMIT $1 OFFSET $2
	`, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat aset: %w", err)
	}
	defer rows.Close()

	items := make([]domain.AssetRecord, 0)
	for rows.Next() {
		var a domain.AssetRecord
		if err := rows.Scan(&a.ID, &a.AssetCode, &a.Name, &a.Category, &a.Location, &a.Condition, &a.Notes); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris aset: %w", err)
		}
		items = append(items, a)
	}
	return items, total, rows.Err()
}

// ListFacilityTickets memuat daftar tiket kerusakan terpaginasi.
func (r *Repository) ListFacilityTickets(ctx context.Context, p domain.Pagination) ([]domain.FacilityTicket, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `SELECT COUNT(*) FROM facility_tickets`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung tiket sarpras: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, ticket_code, location, title, description, priority, status, created_at
		FROM facility_tickets
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat tiket sarpras: %w", err)
	}
	defer rows.Close()

	items := make([]domain.FacilityTicket, 0)
	for rows.Next() {
		var t domain.FacilityTicket
		if err := rows.Scan(&t.ID, &t.TicketCode, &t.Location, &t.Title, &t.Description, &t.Priority, &t.Status, &t.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris tiket sarpras: %w", err)
		}
		items = append(items, t)
	}
	return items, total, rows.Err()
}

// CreateFacilityTicket membuat tiket kerusakan baru.
func (r *Repository) CreateFacilityTicket(ctx context.Context, reportedBy string, input domain.CreateTicketInput) (domain.FacilityTicket, error) {
	suffix, err := randomHex(4)
	if err != nil {
		return domain.FacilityTicket{}, fmt.Errorf("gagal membuat kode tiket: %w", err)
	}
	ticketCode := "TKT-" + suffix

	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var t domain.FacilityTicket
	err = r.pool.QueryRow(qCtx, `
		INSERT INTO facility_tickets (ticket_code, asset_id, reported_by, location, title, description, priority)
		VALUES ($1, $2::uuid, $3::uuid, $4, $5, $6, $7)
		RETURNING id::text, ticket_code, location, title, description, priority, status, created_at
	`, ticketCode, input.AssetID, reportedBy, input.Location, input.Title, input.Description, input.Priority).Scan(
		&t.ID, &t.TicketCode, &t.Location, &t.Title, &t.Description, &t.Priority, &t.Status, &t.CreatedAt,
	)
	if err != nil {
		return domain.FacilityTicket{}, fmt.Errorf("gagal menyimpan tiket sarpras: %w", err)
	}
	return t, nil
}

// ListRoomBookings memuat daftar booking ruang terpaginasi.
func (r *Repository) ListRoomBookings(ctx context.Context, p domain.Pagination) ([]domain.RoomBooking, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `SELECT COUNT(*) FROM room_bookings`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung booking ruang: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, room_name, purpose, start_at, end_at, status
		FROM room_bookings
		ORDER BY start_at DESC
		LIMIT $1 OFFSET $2
	`, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat booking ruang: %w", err)
	}
	defer rows.Close()

	items := make([]domain.RoomBooking, 0)
	for rows.Next() {
		var b domain.RoomBooking
		if err := rows.Scan(&b.ID, &b.RoomName, &b.Purpose, &b.StartAt, &b.EndAt, &b.Status); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris booking ruang: %w", err)
		}
		items = append(items, b)
	}
	return items, total, rows.Err()
}

// CreateRoomBooking menyimpan permintaan booking ruang baru.
func (r *Repository) CreateRoomBooking(ctx context.Context, bookedBy string, input domain.CreateBookingInput) (domain.RoomBooking, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var b domain.RoomBooking
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO room_bookings (room_name, booked_by, purpose, start_at, end_at)
		VALUES ($1, $2::uuid, $3, $4, $5)
		RETURNING id::text, room_name, purpose, start_at, end_at, status
	`, input.RoomName, bookedBy, input.Purpose, input.StartAt, input.EndAt).Scan(
		&b.ID, &b.RoomName, &b.Purpose, &b.StartAt, &b.EndAt, &b.Status,
	)
	if err != nil {
		return domain.RoomBooking{}, fmt.Errorf("gagal menyimpan booking ruang: %w", err)
	}
	return b, nil
}

// ListLibraryBooks memuat katalog buku perpustakaan terpaginasi.
func (r *Repository) ListLibraryBooks(ctx context.Context, p domain.Pagination) ([]domain.LibraryBook, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `SELECT COUNT(*) FROM library_books`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung katalog buku: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, isbn, title, author, category, shelf_location, total_copies, available_copies
		FROM library_books
		ORDER BY title ASC
		LIMIT $1 OFFSET $2
	`, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat katalog buku: %w", err)
	}
	defer rows.Close()

	items := make([]domain.LibraryBook, 0)
	for rows.Next() {
		var b domain.LibraryBook
		if err := rows.Scan(&b.ID, &b.ISBN, &b.Title, &b.Author, &b.Category, &b.ShelfLocation, &b.TotalCopies, &b.AvailableCopies); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris buku: %w", err)
		}
		items = append(items, b)
	}
	return items, total, rows.Err()
}

// ListLibraryLoans memuat sirkulasi peminjaman buku terpaginasi.
func (r *Repository) ListLibraryLoans(ctx context.Context, p domain.Pagination) ([]domain.LibraryLoan, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `SELECT COUNT(*) FROM library_loans`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung peminjaman buku: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT ll.id::text, ll.book_id::text, lb.title, ll.borrowed_at, ll.due_at, ll.returned_at, ll.status, ll.fine_amount
		FROM library_loans ll
		INNER JOIN library_books lb ON lb.id = ll.book_id
		ORDER BY ll.borrowed_at DESC
		LIMIT $1 OFFSET $2
	`, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat peminjaman buku: %w", err)
	}
	defer rows.Close()

	items := make([]domain.LibraryLoan, 0)
	for rows.Next() {
		var l domain.LibraryLoan
		if err := rows.Scan(&l.ID, &l.BookID, &l.BookTitle, &l.BorrowedAt, &l.DueAt, &l.ReturnedAt, &l.Status, &l.FineAmount); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris peminjaman buku: %w", err)
		}
		items = append(items, l)
	}
	return items, total, rows.Err()
}

// FindFileMetadata mencari metadata objek privat R2 di tabel teaching_documents, report_cards, dan letters.
func (r *Repository) FindFileMetadata(ctx context.Context, id string) (domain.FileMetadata, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var meta domain.FileMetadata
	var mimeType *string
	var fileSize *int64
	err := r.pool.QueryRow(qCtx, `
		SELECT id::text, file_key, COALESCE(mime_type, 'application/octet-stream'), COALESCE(file_size, 0), teacher_id::text
		FROM teaching_documents
		WHERE id = $1::uuid
	`, id).Scan(&meta.ID, &meta.ObjectKey, &mimeType, &fileSize, &meta.OwnerUserID)
	if err == nil {
		meta.Source = "teaching_document"
		meta.FileName = path.Base(meta.ObjectKey)
		if mimeType != nil {
			meta.MimeType = *mimeType
		}
		if fileSize != nil {
			meta.FileSize = *fileSize
		}
		return meta, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.FileMetadata{}, fmt.Errorf("gagal mencari perangkat ajar: %w", err)
	}

	err = r.pool.QueryRow(qCtx, `
		SELECT rc.id::text, rc.file_key, rc.class_id::text, rc.is_published, sp.user_id::text,
		       COALESCE(ARRAY(
		           SELECT psl.parent_user_id::text
		           FROM parent_student_links psl
		           WHERE psl.student_profile_id = rc.student_profile_id
		       ), '{}')
		FROM report_cards rc
		INNER JOIN student_profiles sp ON sp.id = rc.student_profile_id
		WHERE rc.id = $1::uuid
	`, id).Scan(&meta.ID, &meta.ObjectKey, &meta.ClassID, &meta.IsPublished, &meta.OwnerUserID, &meta.ParentUserIDs)
	if err == nil {
		meta.Source = "report_card"
		meta.MimeType = "application/pdf"
		meta.FileName = path.Base(meta.ObjectKey)
		return meta, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.FileMetadata{}, fmt.Errorf("gagal mencari e-Rapor: %w", err)
	}

	var fileKey *string
	err = r.pool.QueryRow(qCtx, `
		SELECT id::text, file_key, created_by::text
		FROM letters
		WHERE id = $1::uuid AND file_key IS NOT NULL
	`, id).Scan(&meta.ID, &fileKey, &meta.OwnerUserID)
	if err == nil && fileKey != nil {
		meta.ObjectKey = *fileKey
		meta.Source = "letter"
		meta.MimeType = "application/pdf"
		meta.FileName = path.Base(meta.ObjectKey)
		return meta, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return domain.FileMetadata{}, fmt.Errorf("gagal mencari surat: %w", err)
	}

	var uploadedBy *string
	err = r.pool.QueryRow(qCtx, `
		SELECT id::text, file_key, uploaded_by::text
		FROM spj_documents
		WHERE id = $1::uuid
	`, id).Scan(&meta.ID, &meta.ObjectKey, &uploadedBy)
	if err == nil {
		meta.Source = "finance_spj"
		meta.MimeType = "application/octet-stream"
		meta.FileName = path.Base(meta.ObjectKey)
		if uploadedBy != nil {
			meta.OwnerUserID = *uploadedBy
		}
		return meta, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.FileMetadata{}, fmt.Errorf("gagal mencari dokumen SPJ: %w", err)
	}
	return domain.FileMetadata{}, pgx.ErrNoRows
}

// IsParentOfStudent memverifikasi relasi kepemilikan anak pada parent_student_links.
func (r *Repository) IsParentOfStudent(ctx context.Context, parentUserID, studentID string) (bool, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var exists bool
	err := r.pool.QueryRow(qCtx, `
		SELECT EXISTS (
			SELECT 1 FROM parent_student_links
			WHERE parent_user_id = $1::uuid AND student_profile_id = $2::uuid
		)
	`, parentUserID, studentID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("gagal memverifikasi relasi orang tua-anak: %w", err)
	}
	return exists, nil
}

// ListChildLibraryLoans memuat daftar peminjaman & riwayat pengembalian buku perpustakaan milik seorang siswa.
func (r *Repository) ListChildLibraryLoans(ctx context.Context, studentID string, p domain.Pagination) ([]domain.LibraryLoan, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*)
		FROM library_loans ll
		INNER JOIN student_profiles sp ON sp.user_id = ll.borrower_user_id
		WHERE sp.id = $1::uuid
	`, studentID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung peminjaman buku anak: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT ll.id::text, ll.book_id::text, lb.title, ll.borrowed_at, ll.due_at, ll.returned_at, ll.status, ll.fine_amount
		FROM library_loans ll
		INNER JOIN library_books lb ON lb.id = ll.book_id
		INNER JOIN student_profiles sp ON sp.user_id = ll.borrower_user_id
		WHERE sp.id = $1::uuid
		ORDER BY ll.borrowed_at DESC
		LIMIT $2 OFFSET $3
	`, studentID, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat peminjaman buku anak: %w", err)
	}
	defer rows.Close()

	items := make([]domain.LibraryLoan, 0)
	for rows.Next() {
		var l domain.LibraryLoan
		if err := rows.Scan(&l.ID, &l.BookID, &l.BookTitle, &l.BorrowedAt, &l.DueAt, &l.ReturnedAt, &l.Status, &l.FineAmount); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris peminjaman buku anak: %w", err)
		}
		items = append(items, l)
	}
	return items, total, rows.Err()
}

// ListStudentLibraryLoans memuat peminjaman & riwayat pengembalian buku pribadi siswa (borrower_user_id = p.ID).
func (r *Repository) ListStudentLibraryLoans(ctx context.Context, borrowerUserID, status string, p domain.Pagination) ([]domain.LibraryLoan, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*)
		FROM library_loans
		WHERE borrower_user_id = $1::uuid
		  AND ($2 = '' OR status = $2)
	`, borrowerUserID, status).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung peminjaman buku siswa: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT ll.id::text, ll.book_id::text, lb.title, ll.borrowed_at, ll.due_at, ll.returned_at, ll.status, ll.fine_amount
		FROM library_loans ll
		INNER JOIN library_books lb ON lb.id = ll.book_id
		WHERE ll.borrower_user_id = $1::uuid
		  AND ($2 = '' OR ll.status = $2)
		ORDER BY ll.borrowed_at DESC
		LIMIT $3 OFFSET $4
	`, borrowerUserID, status, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat peminjaman buku siswa: %w", err)
	}
	defer rows.Close()

	items := make([]domain.LibraryLoan, 0)
	for rows.Next() {
		var l domain.LibraryLoan
		if err := rows.Scan(&l.ID, &l.BookID, &l.BookTitle, &l.BorrowedAt, &l.DueAt, &l.ReturnedAt, &l.Status, &l.FineAmount); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris peminjaman buku siswa: %w", err)
		}
		items = append(items, l)
	}
	return items, total, rows.Err()
}

func randomHex(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
