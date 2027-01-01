package domain

import (
	"context"
	"time"
)

// ArticleDetail adalah detail penuh satu artikel publik.
type ArticleDetail struct {
	ArticleSummary
	Content string `json:"content"`
	Status  string `json:"status"`
}

// CreateArticleInput adalah input pembuatan artikel CMS.
type CreateArticleInput struct {
	Slug          string  `json:"slug"`
	Title         string  `json:"title"`
	Excerpt       *string `json:"excerpt,omitempty"`
	Content       string  `json:"content"`
	CoverImageKey *string `json:"coverImageKey,omitempty"`
	Category      string  `json:"category"`
	Status        string  `json:"status"`
}

// CreateBannerInput adalah input pembuatan hero banner CMS.
type CreateBannerInput struct {
	Title        string  `json:"title"`
	Subtitle     *string `json:"subtitle,omitempty"`
	ImageKey     string  `json:"imageKey"`
	CTALabel     *string `json:"ctaLabel,omitempty"`
	CTAURL       *string `json:"ctaUrl,omitempty"`
	DisplayOrder int     `json:"displayOrder"`
}

// CreateAnnouncementInput adalah input pembuatan pengumuman CMS.
type CreateAnnouncementInput struct {
	Title          string `json:"title"`
	Content        string `json:"content"`
	TargetAudience string `json:"targetAudience"`
	IsPinned       bool   `json:"isPinned"`
}

// AlumniRecord merepresentasikan data alumni sekolah.
type AlumniRecord struct {
	ID             string  `json:"id"`
	FullName       string  `json:"fullName"`
	GraduationYear int     `json:"graduationYear"`
	CurrentSchool  *string `json:"currentSchool,omitempty"`
	Occupation     *string `json:"occupation,omitempty"`
	IsVerified     bool    `json:"isVerified"`
}

// LetterVerification adalah hasil verifikasi publik QR token E-Persuratan.
type LetterVerification struct {
	Valid        bool       `json:"valid"`
	LetterNumber string     `json:"letterNumber"`
	Category     string     `json:"category"`
	Subject      string     `json:"subject"`
	Status       string     `json:"status"`
	IssuedAt     *time.Time `json:"issuedAt,omitempty"`
}

// CreateBookInput adalah input katalog buku baru.
type CreateBookInput struct {
	ISBN          *string `json:"isbn,omitempty"`
	Title         string  `json:"title"`
	Author        *string `json:"author,omitempty"`
	Category      *string `json:"category,omitempty"`
	ShelfLocation *string `json:"shelfLocation,omitempty"`
	TotalCopies   int     `json:"totalCopies"`
}

// CreateLoanInput adalah input peminjaman buku perpustakaan.
type CreateLoanInput struct {
	BookID         string    `json:"bookId"`
	BorrowerUserID string    `json:"borrowerUserId"`
	DueAt          time.Time `json:"dueAt"`
}

// CacheInvalidator adalah interface opsional untuk menghapus kunci cache publik saat mutasi CMS.
type CacheInvalidator interface {
	DeleteKey(ctx context.Context, key string) error
}

// OpsExtendedRepository menyediakan operasi lanjutan CMS, verifikasi QR surat, sarpras, dan perpustakaan.
type OpsExtendedRepository interface {
	ListPublicArticles(ctx context.Context, category string, p Pagination) ([]ArticleSummary, int, error)
	GetArticleBySlug(ctx context.Context, slug string) (ArticleDetail, error)
	ListPublicAnnouncements(ctx context.Context, p Pagination) ([]Announcement, int, error)
	VerifyLetterByQRToken(ctx context.Context, qrToken string) (LetterVerification, error)

	CreateArticle(ctx context.Context, authorID string, input CreateArticleInput) (ArticleDetail, error)
	DeleteArticle(ctx context.Context, id string) error
	CreateBanner(ctx context.Context, input CreateBannerInput) (HeroBanner, error)
	DeleteBanner(ctx context.Context, id string) error
	CreateAnnouncement(ctx context.Context, createdBy string, input CreateAnnouncementInput) (Announcement, error)
	DeleteAnnouncement(ctx context.Context, id string) error
	ListAlumni(ctx context.Context, p Pagination) ([]AlumniRecord, int, error)
	CreateAlumni(ctx context.Context, rec AlumniRecord) (AlumniRecord, error)
	ListFeedbacks(ctx context.Context, status string, p Pagination) ([]PublicFeedbackRecord, int, error)
	UpdateFeedbackStatus(ctx context.Context, id, handlerID, status, note string) error

	UpdateTicketStatus(ctx context.Context, id, status string) error
	HasRoomBookingConflict(ctx context.Context, input CreateBookingInput) (bool, error)

	CreateBook(ctx context.Context, input CreateBookInput) (LibraryBook, error)
	CreateLoan(ctx context.Context, processedBy string, input CreateLoanInput) (LibraryLoan, error)
	ReturnLoan(ctx context.Context, loanID string) (LibraryLoan, error)
}
