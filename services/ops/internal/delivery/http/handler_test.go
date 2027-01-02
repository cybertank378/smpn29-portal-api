package http

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

type stubOpsRepo struct {
	fileMeta domain.FileMetadata
	fileErr  error
}

func (s *stubOpsRepo) GetPublicHome(_ context.Context) (domain.PublicHomeData, error) {
	return domain.PublicHomeData{Stats: domain.SchoolStats{ActiveStudents: 840}}, nil
}
func (s *stubOpsRepo) CreateFeedback(_ context.Context, input domain.PublicFeedbackInput) (domain.PublicFeedbackRecord, error) {
	return domain.PublicFeedbackRecord{ID: "fb-1", Category: input.Category, Subject: input.Subject, Status: "NEW"}, nil
}
func (s *stubOpsRepo) ListStudents(_ context.Context, _ domain.Pagination) ([]domain.StudentRecord, int, error) {
	return []domain.StudentRecord{}, 0, nil
}
func (s *stubOpsRepo) ListStaff(_ context.Context, _ domain.Pagination) ([]domain.StaffRecord, int, error) {
	return []domain.StaffRecord{}, 0, nil
}
func (s *stubOpsRepo) ListLetters(_ context.Context, _ domain.Pagination) ([]domain.LetterRecord, int, error) {
	return []domain.LetterRecord{}, 0, nil
}
func (s *stubOpsRepo) CreateLetter(_ context.Context, _ string, input domain.CreateLetterInput) (domain.LetterRecord, error) {
	return domain.LetterRecord{ID: "l-1", LetterNumber: "001/SK/SMPN29/2027", QRToken: "abc", Category: input.Category, Subject: input.Subject}, nil
}
func (s *stubOpsRepo) ListAssets(_ context.Context, _ domain.Pagination) ([]domain.AssetRecord, int, error) {
	return []domain.AssetRecord{}, 0, nil
}
func (s *stubOpsRepo) ListFacilityTickets(_ context.Context, _ domain.Pagination) ([]domain.FacilityTicket, int, error) {
	return []domain.FacilityTicket{}, 0, nil
}
func (s *stubOpsRepo) CreateFacilityTicket(_ context.Context, _ string, input domain.CreateTicketInput) (domain.FacilityTicket, error) {
	return domain.FacilityTicket{ID: "t-1", TicketCode: "TKT-1234", Title: input.Title}, nil
}
func (s *stubOpsRepo) ListRoomBookings(_ context.Context, _ domain.Pagination) ([]domain.RoomBooking, int, error) {
	return []domain.RoomBooking{}, 0, nil
}
func (s *stubOpsRepo) CreateRoomBooking(_ context.Context, _ string, input domain.CreateBookingInput) (domain.RoomBooking, error) {
	return domain.RoomBooking{ID: "b-1", RoomName: input.RoomName}, nil
}
func (s *stubOpsRepo) ListLibraryBooks(_ context.Context, _ domain.Pagination) ([]domain.LibraryBook, int, error) {
	return []domain.LibraryBook{{ID: "bk-1", Title: "Matematika Kelas 7"}}, 1, nil
}
func (s *stubOpsRepo) ListLibraryLoans(_ context.Context, _ domain.Pagination) ([]domain.LibraryLoan, int, error) {
	return []domain.LibraryLoan{}, 0, nil
}
func (s *stubOpsRepo) FindFileMetadata(_ context.Context, _ string) (domain.FileMetadata, error) {
	if s.fileErr != nil {
		return domain.FileMetadata{}, s.fileErr
	}
	return s.fileMeta, nil
}

type stubCache struct {
	data map[string][]byte
}

func (c *stubCache) GetBytes(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := c.data[key]
	return v, ok, nil
}
func (c *stubCache) SetBytes(_ context.Context, key string, value []byte, _ time.Duration) error {
	c.data[key] = value
	return nil
}
func (c *stubCache) AllowRateLimit(_ context.Context, _ string, _ int64, _ time.Duration) (bool, error) {
	return true, nil
}

type stubStorage struct{}

func (s stubStorage) PutObject(_ context.Context, _, _ string, _ io.Reader, _ int64) error { return nil }
func (s stubStorage) GetObject(_ context.Context, _ string) (domain.ObjectStream, error) {
	body := "pdf-bytes"
	return domain.ObjectStream{
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentType:   "application/pdf",
		ContentLength: int64(len(body)),
	}, nil
}

func TestOpsPublicHomeCacheAndFeedback(t *testing.T) {
	cache := &stubCache{data: make(map[string][]byte)}
	app := fiber.New()
	NewHandler(&stubOpsRepo{}, cache, stubStorage{}).RegisterRoutes(app, func(c *fiber.Ctx) error {
		return c.Next()
	}, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	// Miss
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/public/home", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("home miss gagal: err=%v status=%d", err, resp.StatusCode)
	}
	var res map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&res)
	if res["meta"].(map[string]any)["cache"] != "miss" {
		t.Fatalf("diharapkan cache miss, dapat %+v", res["meta"])
	}

	// Hit
	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/public/home", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("home hit gagal: err=%v status=%d", err, resp.StatusCode)
	}
	_ = json.NewDecoder(resp.Body).Decode(&res)
	if res["meta"].(map[string]any)["cache"] != "hit" {
		t.Fatalf("diharapkan cache hit, dapat %+v", res["meta"])
	}

	// Feedback created
	fbBody := []byte(`{"senderName":"Budi","subject":"Lampu","message":"Mati di koridor","category":"COMPLAINT"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/public/feedback", bytes.NewReader(fbBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("feedback gagal: err=%v status=%d", err, resp.StatusCode)
	}
}

func TestOpsFileStreamingRBACAndPagination(t *testing.T) {
	injectStudent := func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:          "siswa-2",
			Roles:       []string{"STUDENT"},
			Permissions: []string{"profile.read"},
		})
		return c.Next()
	}

	// Forbidden
	appForbidden := fiber.New()
	NewHandler(&stubOpsRepo{
		fileMeta: domain.FileMetadata{ID: "rc-1", Source: "report_card", OwnerUserID: "siswa-1", ClassID: "class-7a"},
	}, nil, stubStorage{}).RegisterRoutes(appForbidden, injectStudent, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	resp, err := appForbidden.Test(httptest.NewRequest(http.MethodGet, "/api/v1/files/rc-1", nil))
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("diharapkan 403, dapat err=%v status=%d", err, resp.StatusCode)
	}

	// Not found
	appNotFound := fiber.New()
	NewHandler(&stubOpsRepo{fileErr: pgx.ErrNoRows}, nil, stubStorage{}).RegisterRoutes(appNotFound, injectStudent, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	resp, err = appNotFound.Test(httptest.NewRequest(http.MethodGet, "/api/v1/files/missing", nil))
	if err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("diharapkan 404, dapat err=%v status=%d", err, resp.StatusCode)
	}

	// Pagination meta on library books
	resp, err = appNotFound.Test(httptest.NewRequest(http.MethodGet, "/api/v1/library/books?page=1&limit=10", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("library books gagal: err=%v status=%d", err, resp.StatusCode)
	}
}

type stubStudentOpsRepo struct {
	stubOpsRepo
	lastBorrowerID string
	lastStatus     string
	loans          []domain.LibraryLoan
}

func (s *stubStudentOpsRepo) ListStudentLibraryLoans(_ context.Context, borrowerUserID, status string, _ domain.Pagination) ([]domain.LibraryLoan, int, error) {
	s.lastBorrowerID = borrowerUserID
	s.lastStatus = status
	return s.loans, len(s.loans), nil
}

func TestOpsStudentLibraryLoansAndUnpublishedReportCard(t *testing.T) {
	now := time.Now().UTC()
	injectStudent := func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:    "siswa-1",
			Roles: []string{"STUDENT"},
		})
		return c.Next()
	}

	// 1. Isolasi peminjaman buku siswa (borrower_user_id = p.ID) + filter status
	repo := &stubStudentOpsRepo{
		loans: []domain.LibraryLoan{
			{ID: "ln-1", BookID: "bk-1", BookTitle: "Matematika", BorrowedAt: now, DueAt: now.Add(7 * 24 * time.Hour), Status: "BORROWED", FineAmount: 0},
		},
	}
	appLoans := fiber.New()
	NewHandler(repo, nil, stubStorage{}).RegisterRoutes(appLoans, injectStudent, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	resp, err := appLoans.Test(httptest.NewRequest(http.MethodGet, "/api/v1/student/library-loans?status=BORROWED&page=1&limit=10", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("diharapkan 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	if repo.lastBorrowerID != "siswa-1" || repo.lastStatus != "BORROWED" {
		t.Fatalf("filter siswa tidak sesuai: borrower=%s status=%s", repo.lastBorrowerID, repo.lastStatus)
	}

	resp, _ = appLoans.Test(httptest.NewRequest(http.MethodGet, "/api/v1/student/library-loans?status=INVALID", nil))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=INVALID seharusnya 400, dapat %d", resp.StatusCode)
	}

	// 2. Proteksi e-Rapor milik sendiri yang belum dipublikasikan -> 403
	appUnpub := fiber.New()
	NewHandler(&stubOpsRepo{
		fileMeta: domain.FileMetadata{
			ID:          "rc-unpub",
			Source:      "report_card",
			OwnerUserID: "siswa-1",
			ClassID:     "class-7a",
			IsPublished: false,
		},
	}, nil, stubStorage{}).RegisterRoutes(appUnpub, injectStudent, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	resp, err = appUnpub.Test(httptest.NewRequest(http.MethodGet, "/api/v1/files/rc-unpub", nil))
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("e-Rapor belum terbit milik sendiri seharusnya 403, dapat err=%v status=%d", err, resp.StatusCode)
	}

	// 3. e-Rapor milik sendiri yang sudah dipublikasikan -> 200
	appPub := fiber.New()
	NewHandler(&stubOpsRepo{
		fileMeta: domain.FileMetadata{
			ID:          "rc-pub",
			ObjectKey:   "rapor/siswa-1/2026-1.pdf",
			FileName:    "rapor.pdf",
			MimeType:    "application/pdf",
			Source:      "report_card",
			OwnerUserID: "siswa-1",
			ClassID:     "class-7a",
			IsPublished: true,
		},
	}, nil, stubStorage{}).RegisterRoutes(appPub, injectStudent, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	resp, err = appPub.Test(httptest.NewRequest(http.MethodGet, "/api/v1/files/rc-pub", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("e-Rapor terbit milik sendiri seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
}
