package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

type stubParentOpsRepo struct {
	stubOpsRepo
	linkedStudentID string
	loans           []domain.LibraryLoan
}

func (s *stubParentOpsRepo) IsParentOfStudent(_ context.Context, parentUserID, studentID string) (bool, error) {
	return parentUserID == "parent-1" && studentID == s.linkedStudentID, nil
}

func (s *stubParentOpsRepo) ListChildLibraryLoans(_ context.Context, _ string, _ domain.Pagination) ([]domain.LibraryLoan, int, error) {
	return s.loans, len(s.loans), nil
}

func TestOpsParentReportCardAccess(t *testing.T) {
	injectParent := func(userID string) fiber.Handler {
		return func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
				ID:    userID,
				Roles: []string{"PARENT"},
			})
			return c.Next()
		}
	}

	tests := []struct {
		name       string
		parentID   string
		published  bool
		wantStatus int
	}{
		{name: "Allowed_LinkedChildAndPublished", parentID: "parent-1", published: true, wantStatus: http.StatusOK},
		{name: "Forbidden_LinkedChildButUnpublished", parentID: "parent-1", published: false, wantStatus: http.StatusForbidden},
		{name: "Forbidden_UnlinkedChildEvenIfPublished", parentID: "parent-2", published: true, wantStatus: http.StatusForbidden},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New()
			repo := &stubOpsRepo{
				fileMeta: domain.FileMetadata{
					ID:            "rc-1",
					ObjectKey:     "rapor/s-1/2026-1.pdf",
					FileName:      "rapor.pdf",
					MimeType:      "application/pdf",
					Source:        "report_card",
					OwnerUserID:   "student-user-1",
					ClassID:       "class-7a",
					IsPublished:   tc.published,
					ParentUserIDs: []string{"parent-1"},
				},
			}
			NewHandler(repo, nil, stubStorage{}).RegisterRoutes(app, injectParent(tc.parentID), func(c *fiber.Ctx) error {
				return c.SendStatus(fiber.StatusOK)
			})
			resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/files/rc-1", nil))
			if err != nil {
				t.Fatalf("request gagal: %v", err)
			}
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("diharapkan status %d, dapat %d", tc.wantStatus, resp.StatusCode)
			}
		})
	}
}

func TestOpsParentLibraryLoans_OwnershipIsolation(t *testing.T) {
	now := time.Now().UTC()
	due := now.Add(7 * 24 * time.Hour)
	repo := &stubParentOpsRepo{
		linkedStudentID: "student-1",
		loans: []domain.LibraryLoan{
			{
				ID:         "loan-1",
				BookID:     "book-1",
				BookTitle:  "IPA Terpadu Kelas 8",
				BorrowedAt: now,
				DueAt:      due,
				Status:     "BORROWED",
				FineAmount: 0,
			},
			{
				ID:         "loan-2",
				BookID:     "book-2",
				BookTitle:  "Bahasa Indonesia",
				BorrowedAt: now.Add(-14 * 24 * time.Hour),
				DueAt:      now.Add(-7 * 24 * time.Hour),
				ReturnedAt: &now,
				Status:     "RETURNED",
				FineAmount: 2000,
			},
		},
	}

	app := fiber.New()
	NewHandler(repo, nil, stubStorage{}).RegisterRoutes(app, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:    "parent-1",
			Roles: []string{"PARENT"},
		})
		return c.Next()
	}, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	// 403 untuk anak orang lain
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/parent/children/student-other/library-loans", nil))
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("diharapkan 403, dapat err=%v status=%d", err, resp.StatusCode)
	}

	// 200 untuk anak sendiri
	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/parent/children/student-1/library-loans", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("diharapkan 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	var body struct {
		Success bool                 `json:"success"`
		Data    []domain.LibraryLoan `json:"data"`
		Meta    domain.Pagination    `json:"meta"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("gagal decode response: %v", err)
	}
	if !body.Success || len(body.Data) != 2 || body.Meta.Total != 2 {
		t.Fatalf("response tidak sesuai: %+v", body)
	}
	if body.Data[1].FineAmount != 2000 || body.Data[0].Status != "BORROWED" {
		t.Fatalf("detail pinjaman tidak sesuai: %+v", body.Data)
	}
}
