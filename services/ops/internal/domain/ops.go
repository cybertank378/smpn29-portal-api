package domain

import (
	"context"
	"io"
	"slices"
	"time"
)

// Pagination menyimpan parameter offset pagination.
type Pagination struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// Offset mengembalikan nilai SQL OFFSET berdasarkan Page & Limit.
func (p Pagination) Offset() int {
	if p.Page <= 1 {
		return 0
	}
	return (p.Page - 1) * p.Limit
}

// CMS Publik
type HeroBanner struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Subtitle     *string `json:"subtitle,omitempty"`
	ImageKey     string  `json:"imageKey"`
	CTALabel     *string `json:"ctaLabel,omitempty"`
	CTAURL       *string `json:"ctaUrl,omitempty"`
	DisplayOrder int     `json:"displayOrder"`
}

type ArticleSummary struct {
	ID            string     `json:"id"`
	Slug          string     `json:"slug"`
	Title         string     `json:"title"`
	Excerpt       *string    `json:"excerpt,omitempty"`
	CoverImageKey *string    `json:"coverImageKey,omitempty"`
	Category      string     `json:"category"`
	PublishedAt   *time.Time `json:"publishedAt,omitempty"`
}

type Announcement struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Content  string    `json:"content"`
	IsPinned bool      `json:"isPinned"`
	StartsAt time.Time `json:"startsAt"`
}

type SchoolStats struct {
	ActiveStudents   int64 `json:"activeStudents"`
	TotalStaff       int64 `json:"totalStaff"`
	TotalClasses     int64 `json:"totalClasses"`
	Extracurriculars int64 `json:"extracurriculars"`
}

type PublicHomeData struct {
	Banners       []HeroBanner     `json:"banners"`
	Stats         SchoolStats      `json:"stats"`
	LatestNews    []ArticleSummary `json:"latestNews"`
	Announcements []Announcement   `json:"announcements"`
}

type PublicFeedbackInput struct {
	SenderName  string  `json:"senderName"`
	SenderEmail *string `json:"senderEmail,omitempty"`
	SenderPhone *string `json:"senderPhone,omitempty"`
	Category    string  `json:"category"`
	Subject     string  `json:"subject"`
	Message     string  `json:"message"`
}

type PublicFeedbackRecord struct {
	ID        string    `json:"id"`
	Category  string    `json:"category"`
	Subject   string    `json:"subject"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// Administration (SIS, GTK, E-Persuratan QR)
type StudentRecord struct {
	ID        string  `json:"id"`
	NIS       string  `json:"nis"`
	NISN      *string `json:"nisn,omitempty"`
	FullName  string  `json:"fullName"`
	Gender    string  `json:"gender"`
	ClassName *string `json:"className,omitempty"`
	Status    string  `json:"status"`
}

type StaffRecord struct {
	ID               string  `json:"id"`
	NIP              *string `json:"nip,omitempty"`
	NUPTK            *string `json:"nuptk,omitempty"`
	FullName         string  `json:"fullName"`
	EmploymentStatus string  `json:"employmentStatus"`
	PositionTitle    *string `json:"positionTitle,omitempty"`
}

type LetterRecord struct {
	ID           string     `json:"id"`
	LetterNumber string     `json:"letterNumber"`
	QRToken      string     `json:"qrToken"`
	Category     string     `json:"category"`
	Subject      string     `json:"subject"`
	Recipient    *string    `json:"recipient,omitempty"`
	Status       string     `json:"status"`
	IssuedAt     *time.Time `json:"issuedAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
}

type CreateLetterInput struct {
	Category  string  `json:"category"`
	Subject   string  `json:"subject"`
	Recipient *string `json:"recipient,omitempty"`
}

// Facilities (Aset, Tiket Kerusakan, Booking Ruang)
type AssetRecord struct {
	ID        string  `json:"id"`
	AssetCode string  `json:"assetCode"`
	Name      string  `json:"name"`
	Category  string  `json:"category"`
	Location  string  `json:"location"`
	Condition string  `json:"condition"`
	Notes     *string `json:"notes,omitempty"`
}

type FacilityTicket struct {
	ID          string    `json:"id"`
	TicketCode  string    `json:"ticketCode"`
	Location    string    `json:"location"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Priority    string    `json:"priority"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
}

type CreateTicketInput struct {
	AssetID     *string `json:"assetId,omitempty"`
	Location    string  `json:"location"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Priority    string  `json:"priority"`
}

type RoomBooking struct {
	ID       string    `json:"id"`
	RoomName string    `json:"roomName"`
	Purpose  string    `json:"purpose"`
	StartAt  time.Time `json:"startAt"`
	EndAt    time.Time `json:"endAt"`
	Status   string    `json:"status"`
}

type CreateBookingInput struct {
	RoomName string    `json:"roomName"`
	Purpose  string    `json:"purpose"`
	StartAt  time.Time `json:"startAt"`
	EndAt    time.Time `json:"endAt"`
}

// Library
type LibraryBook struct {
	ID              string  `json:"id"`
	ISBN            *string `json:"isbn,omitempty"`
	Title           string  `json:"title"`
	Author          *string `json:"author,omitempty"`
	Category        *string `json:"category,omitempty"`
	ShelfLocation   *string `json:"shelfLocation,omitempty"`
	TotalCopies     int     `json:"totalCopies"`
	AvailableCopies int     `json:"availableCopies"`
}

type LibraryLoan struct {
	ID         string     `json:"id"`
	BookID     string     `json:"bookId"`
	BookTitle  string     `json:"bookTitle"`
	BorrowedAt time.Time  `json:"borrowedAt"`
	DueAt      time.Time  `json:"dueAt"`
	ReturnedAt *time.Time `json:"returnedAt,omitempty"`
	Status     string     `json:"status"`
	FineAmount int        `json:"fineAmount"`
}

// Private Files (Cloudflare R2)
type FileMetadata struct {
	ID            string
	ObjectKey     string
	FileName      string
	MimeType      string
	FileSize      int64
	Source        string // "teaching_document", "report_card", "letter"
	OwnerUserID   string
	ClassID       string
	IsPublished   bool
	ParentUserIDs []string
}

// ObjectStream menyimpan stream objek R2.
type ObjectStream struct {
	Body          io.ReadCloser
	ContentType   string
	ContentLength int64
}

// CanReadFile memverifikasi RBAC dan kepemilikan dokumen sebelum streaming dari R2.
func CanReadFile(userID string, roles, perms []string, scopeClassID *string, meta FileMetadata) bool {
	if slices.Contains(perms, "*") || slices.Contains(roles, "PRINCIPAL") {
		return true
	}
	switch meta.Source {
	case "teaching_document":
		if meta.OwnerUserID != "" && meta.OwnerUserID == userID {
			return true
		}
		return slices.Contains(perms, "curriculum.manage") || slices.Contains(roles, "VICE_PRINCIPAL_CURRICULUM")
	case "report_card":
		if slices.Contains(perms, "curriculum.manage") || slices.Contains(roles, "VICE_PRINCIPAL_CURRICULUM") {
			return true
		}
		if slices.Contains(roles, "HOMEROOM_TEACHER") && scopeClassID != nil && *scopeClassID != "" && *scopeClassID == meta.ClassID {
			return true
		}
		if meta.IsPublished && meta.OwnerUserID != "" && meta.OwnerUserID == userID {
			return true
		}
		if meta.IsPublished && slices.Contains(roles, "PARENT") && slices.Contains(meta.ParentUserIDs, userID) {
			return true
		}
		return false
	case "letter":
		if meta.OwnerUserID != "" && meta.OwnerUserID == userID {
			return true
		}
		return slices.Contains(perms, "letters.manage") || slices.Contains(roles, "ADMIN_STAFF")
	case "finance_receipt":
		return slices.Contains(roles, "TREASURER") ||
			slices.Contains(roles, "PRINCIPAL") ||
			slices.Contains(perms, "finance.read") ||
			slices.Contains(perms, "finance.manage")
	case "finance_spj":
		if meta.OwnerUserID != "" && meta.OwnerUserID == userID {
			return true
		}
		return slices.Contains(roles, "TREASURER") ||
			slices.Contains(roles, "PRINCIPAL") ||
			slices.Contains(perms, "finance.read") ||
			slices.Contains(perms, "finance.manage")
	default:
		return meta.OwnerUserID != "" && meta.OwnerUserID == userID
	}
}

// CacheStore mendefinisikan operasi Redis untuk cache CMS dan rate limit pengaduan publik.
type CacheStore interface {
	GetBytes(ctx context.Context, key string) ([]byte, bool, error)
	SetBytes(ctx context.Context, key string, value []byte, ttl time.Duration) error
	AllowRateLimit(ctx context.Context, key string, limit int64, window time.Duration) (bool, error)
}

// ObjectStorage mendefinisikan operasi upload & streaming privat Cloudflare R2.
type ObjectStorage interface {
	PutObject(ctx context.Context, key, contentType string, body io.Reader, size int64) error
	GetObject(ctx context.Context, key string) (ObjectStream, error)
}

// OpsRepository mendefinisikan operasi database layanan ops-service.
type OpsRepository interface {
	// CMS
	GetPublicHome(ctx context.Context) (PublicHomeData, error)
	CreateFeedback(ctx context.Context, input PublicFeedbackInput) (PublicFeedbackRecord, error)

	// Administration
	ListStudents(ctx context.Context, p Pagination) ([]StudentRecord, int, error)
	ListStaff(ctx context.Context, p Pagination) ([]StaffRecord, int, error)
	ListLetters(ctx context.Context, p Pagination) ([]LetterRecord, int, error)
	CreateLetter(ctx context.Context, createdBy string, input CreateLetterInput) (LetterRecord, error)

	// Facilities
	ListAssets(ctx context.Context, p Pagination) ([]AssetRecord, int, error)
	ListFacilityTickets(ctx context.Context, p Pagination) ([]FacilityTicket, int, error)
	CreateFacilityTicket(ctx context.Context, reportedBy string, input CreateTicketInput) (FacilityTicket, error)
	ListRoomBookings(ctx context.Context, p Pagination) ([]RoomBooking, int, error)
	CreateRoomBooking(ctx context.Context, bookedBy string, input CreateBookingInput) (RoomBooking, error)

	// Library
	ListLibraryBooks(ctx context.Context, p Pagination) ([]LibraryBook, int, error)
	ListLibraryLoans(ctx context.Context, p Pagination) ([]LibraryLoan, int, error)

	// Files
	FindFileMetadata(ctx context.Context, id string) (FileMetadata, error)
}

// ParentOpsRepository mendefinisikan operasi database pendukung portal Orang Tua pada ops-service.
type ParentOpsRepository interface {
	IsParentOfStudent(ctx context.Context, parentUserID, studentID string) (bool, error)
	ListChildLibraryLoans(ctx context.Context, studentID string, p Pagination) ([]LibraryLoan, int, error)
}

// StudentOpsRepository mendefinisikan operasi database pendukung portal Siswa pada ops-service.
type StudentOpsRepository interface {
	ListStudentLibraryLoans(ctx context.Context, borrowerUserID, status string, p Pagination) ([]LibraryLoan, int, error)
}
