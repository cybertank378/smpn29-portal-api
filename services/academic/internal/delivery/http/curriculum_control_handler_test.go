package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

type stubCurriculumControlRepo struct{}

func (stubCurriculumControlRepo) PublishReportCards(_ context.Context, _ string, _ int, _ string) (int64, error) {
	return 32, nil
}
func (stubCurriculumControlRepo) GetJournalCompliance(_ context.Context, _, _, _ string) ([]acadpg.JournalComplianceRow, error) {
	return []acadpg.JournalComplianceRow{{TeacherID: "t-1", TeacherName: "Pak Andi", ExpectedSchedules: 10, FilledJournals: 9, CompliancePercent: 90}}, nil
}
func (stubCurriculumControlRepo) GetCurriculumOverview(_ context.Context) (acadpg.CurriculumOverview, error) {
	return acadpg.CurriculumOverview{TotalSchedules: 120, TeachingDocsPending: 5, TeachingDocsApproved: 40, ReportCardsPublishedPercent: 75, TeacherAbsencesToday: 2}, nil
}

type fakeJobQueue struct {
	lastQueue string
	lastRaw   []byte
}

func (q *fakeJobQueue) Push(_ context.Context, queue string, raw []byte) error {
	q.lastQueue = queue
	q.lastRaw = raw
	return nil
}

func TestCurriculumControl_PublishPDFAndOverview(t *testing.T) {
	queue := &fakeJobQueue{}
	newApp := func(perms ...string) *fiber.App {
		app := fiber.New()
		RegisterCurriculumControlRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "wakakur-1", Permissions: perms})
			return c.Next()
		}, stubCurriculumControlRepo{}, queue)
		return app
	}

	// 1. Tanpa curriculum.manage -> 403
	appDenied := newApp("profile.read")
	resp, _ := appDenied.Test(httptest.NewRequest(http.MethodGet, "/api/v1/curriculum/overview", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("tanpa curriculum.manage seharusnya 403, dapat %d", resp.StatusCode)
	}

	app := newApp("curriculum.manage")

	// 2. Publish massal e-Rapor -> 200
	pubBody := []byte(`{"academicYear":"2026/2027","semester":1,"classId":"class-8a"}`)
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/curriculum/report-cards/publish", bytes.NewReader(pubBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("publish e-Rapor seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 3. Enqueue GENERATE_RAPOR_PDF -> 202 Accepted & queue:jobs:async
	pdfBody := []byte(`{"studentId":"sp-1","academicYear":"2026/2027","semester":1}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/report-cards/generate-pdf", bytes.NewReader(pdfBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusAccepted {
		t.Fatalf("generate-pdf seharusnya 202, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()
	if queue.lastQueue != "queue:jobs:async" {
		t.Fatalf("diharapkan queue:jobs:async, dapat %s", queue.lastQueue)
	}
	var job map[string]any
	_ = json.Unmarshal(queue.lastRaw, &job)
	if job["type"] != "GENERATE_RAPOR_PDF" {
		t.Fatalf("tipe job seharusnya GENERATE_RAPOR_PDF, dapat %+v", job)
	}

	// 4. Compliance & Overview -> 200
	for _, path := range []string{
		"/api/v1/curriculum/journals/compliance?dateFrom=2027-01-01&dateTo=2027-01-31",
		"/api/v1/curriculum/overview",
	} {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s seharusnya 200, dapat err=%v status=%d", path, err, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}
}
