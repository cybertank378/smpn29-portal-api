package http

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

type invalidatingCache struct {
	stubCache
	deleted []string
}

func (c *invalidatingCache) DeleteKey(_ context.Context, key string) error {
	delete(c.data, key)
	c.deleted = append(c.deleted, key)
	return nil
}

type stubExtRepo struct{}

func (s stubExtRepo) ListPublicArticles(_ context.Context, _ string, _ domain.Pagination) ([]domain.ArticleSummary, int, error) {
	return []domain.ArticleSummary{}, 0, nil
}
func (s stubExtRepo) GetArticleBySlug(_ context.Context, _ string) (domain.ArticleDetail, error) {
	return domain.ArticleDetail{}, errors.New("not found")
}
func (s stubExtRepo) ListPublicAnnouncements(_ context.Context, _ domain.Pagination) ([]domain.Announcement, int, error) {
	return []domain.Announcement{}, 0, nil
}
func (s stubExtRepo) VerifyLetterByQRToken(_ context.Context, qr string) (domain.LetterVerification, error) {
	if qr == "valid-qr" {
		return domain.LetterVerification{Valid: true, LetterNumber: "001/SK/SMPN29/2027", Status: "ISSUED"}, nil
	}
	return domain.LetterVerification{}, errors.New("not found")
}
func (s stubExtRepo) CreateArticle(_ context.Context, _ string, input domain.CreateArticleInput) (domain.ArticleDetail, error) {
	return domain.ArticleDetail{ArticleSummary: domain.ArticleSummary{ID: "a-1", Slug: input.Slug, Title: input.Title}, Content: input.Content, Status: input.Status}, nil
}
func (s stubExtRepo) DeleteArticle(_ context.Context, _ string) error { return nil }
func (s stubExtRepo) CreateBanner(_ context.Context, input domain.CreateBannerInput) (domain.HeroBanner, error) {
	return domain.HeroBanner{ID: "b-1", Title: input.Title}, nil
}
func (s stubExtRepo) DeleteBanner(_ context.Context, _ string) error { return nil }
func (s stubExtRepo) CreateAnnouncement(_ context.Context, _ string, input domain.CreateAnnouncementInput) (domain.Announcement, error) {
	return domain.Announcement{ID: "an-1", Title: input.Title, StartsAt: time.Now()}, nil
}
func (s stubExtRepo) DeleteAnnouncement(_ context.Context, _ string) error { return nil }
func (s stubExtRepo) ListAlumni(_ context.Context, _ domain.Pagination) ([]domain.AlumniRecord, int, error) {
	return []domain.AlumniRecord{}, 0, nil
}
func (s stubExtRepo) CreateAlumni(_ context.Context, rec domain.AlumniRecord) (domain.AlumniRecord, error) {
	return rec, nil
}
func (s stubExtRepo) ListFeedbacks(_ context.Context, _ string, _ domain.Pagination) ([]domain.PublicFeedbackRecord, int, error) {
	return []domain.PublicFeedbackRecord{}, 0, nil
}
func (s stubExtRepo) UpdateFeedbackStatus(_ context.Context, _, _, _, _ string) error { return nil }
func (s stubExtRepo) UpdateTicketStatus(_ context.Context, _, _ string) error         { return nil }
func (s stubExtRepo) HasRoomBookingConflict(_ context.Context, _ domain.CreateBookingInput) (bool, error) {
	return false, nil
}
func (s stubExtRepo) CreateBook(_ context.Context, input domain.CreateBookInput) (domain.LibraryBook, error) {
	return domain.LibraryBook{ID: "bk-1", Title: input.Title, TotalCopies: input.TotalCopies}, nil
}
func (s stubExtRepo) CreateLoan(_ context.Context, _ string, input domain.CreateLoanInput) (domain.LibraryLoan, error) {
	return domain.LibraryLoan{ID: "ln-1", BookID: input.BookID, Status: "BORROWED"}, nil
}
func (s stubExtRepo) ReturnLoan(_ context.Context, id string) (domain.LibraryLoan, error) {
	return domain.LibraryLoan{ID: id, Status: "RETURNED"}, nil
}

func TestCMSCacheInvalidationAndQRVerification(t *testing.T) {
	cache := &invalidatingCache{stubCache: stubCache{data: map[string][]byte{
		publicHomeCacheKey:     []byte(`{}`),
		publicArticlesCacheKey: []byte(`{}`),
	}}}
	h := NewHandler(&stubOpsRepo{}, cache, stubStorage{})
	h.SetExtendedRepo(stubExtRepo{})

	app := fiber.New()
	h.RegisterRoutes(app, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:          "humas-1",
			Roles:       []string{"VICE_PRINCIPAL_PR"},
			Permissions: []string{"cms.manage"},
		})
		return c.Next()
	}, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	// Mutasi artikel wajib menghapus cache publik
	body := []byte(`{"slug":"berita-baru","title":"Berita Baru","content":"Isi berita","status":"PUBLISHED"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/cms/articles", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create article gagal: err=%v status=%d", err, resp.StatusCode)
	}
	if _, stillExists := cache.data[publicHomeCacheKey]; stillExists {
		t.Fatal("cache public home seharusnya dihapus setelah mutasi CMS")
	}

	// Verifikasi QR surat valid vs tidak valid
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/public/letters/verify/valid-qr", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("QR valid seharusnya 200, dapat %d", resp.StatusCode)
	}
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/public/letters/verify/bad-qr", nil))
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("QR tidak valid seharusnya 404, dapat %d", resp.StatusCode)
	}
}

func TestOpsRBACGuards_LibraryAndFacilities(t *testing.T) {
	h := NewHandler(&stubOpsRepo{}, nil, stubStorage{})
	h.SetExtendedRepo(stubExtRepo{})

	app := fiber.New()
	h.RegisterRoutes(app, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:          "student-1",
			Roles:       []string{"STUDENT"},
			Permissions: []string{"profile.read"},
		})
		return c.Next()
	}, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	// Arrange & Act: STUDENT mencoba ubah status tiket sarpras -> 403
	reqTicket := httptest.NewRequest(http.MethodPatch, "/api/v1/facilities/tickets/t-1/status", bytes.NewReader([]byte(`{"status":"RESOLVED"}`)))
	reqTicket.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(reqTicket)
	// Assert
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("STUDENT seharusnya 403 pada PATCH ticket status, dapat err=%v status=%d", err, resp.StatusCode)
	}

	// Arrange & Act: STUDENT mencoba tambah buku perpustakaan -> 403
	reqBook := httptest.NewRequest(http.MethodPost, "/api/v1/library/books", bytes.NewReader([]byte(`{"title":"Buku Uji","totalCopies":2}`)))
	reqBook.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(reqBook)
	// Assert
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("STUDENT seharusnya 403 pada POST library books, dapat err=%v status=%d", err, resp.StatusCode)
	}
}
