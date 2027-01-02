package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

type stubDisciplineActionsRepo struct {
	notFound bool
}

func (s stubDisciplineActionsRepo) GetDisciplineWatchlist(_ context.Context, _ int) ([]acadpg.DisciplineWatchlistItem, error) {
	return []acadpg.DisciplineWatchlistItem{{StudentProfileID: "sp-1", StudentName: "Budi", TotalViolationPoints: 65}}, nil
}
func (s stubDisciplineActionsRepo) ListDisciplineActions(_ context.Context, _, _, _ string) ([]acadpg.DisciplineAction, error) {
	return []acadpg.DisciplineAction{{ID: "da-1", StudentProfileID: "sp-1", ActionType: "SP1", TotalPointsAtIssue: 65, Status: "ISSUED"}}, nil
}
func (s stubDisciplineActionsRepo) CreateDisciplineAction(_ context.Context, _ string, in acadpg.DisciplineAction) (acadpg.DisciplineAction, error) {
	in.ID = "da-new"
	in.TotalPointsAtIssue = 65
	in.Status = "ISSUED"
	return in, nil
}
func (s stubDisciplineActionsRepo) UpdateDisciplineAction(_ context.Context, _, _ string, _ *string) error {
	if s.notFound {
		return acadpg.ErrDisciplineActionNotFound
	}
	return nil
}

func TestDisciplineActions_RBACAndValidation(t *testing.T) {
	newApp := func(repo stubDisciplineActionsRepo, perms ...string) *fiber.App {
		app := fiber.New()
		RegisterDisciplineActionsRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "sa-1", Permissions: perms})
			return c.Next()
		}, repo)
		return app
	}

	// 1. Non-kesiswaan -> 403
	appDenied := newApp(stubDisciplineActionsRepo{}, "profile.read")
	resp, _ := appDenied.Test(httptest.NewRequest(http.MethodGet, "/api/v1/student-affairs/discipline-points/watchlist", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("role non-kesiswaan seharusnya 403, dapat %d", resp.StatusCode)
	}

	// 2. Kesiswaan: watchlist, list, create, patch -> 200/201
	app := newApp(stubDisciplineActionsRepo{}, "discipline.manage")
	for _, path := range []string{
		"/api/v1/student-affairs/discipline-points/watchlist?minPoints=50",
		"/api/v1/student-affairs/discipline-actions?actionType=SP1&status=ISSUED",
	} {
		resp, _ = app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s seharusnya 200, dapat %d", path, resp.StatusCode)
		}
	}

	valid := []byte(`{"studentProfileId":"sp-1","actionType":"SP1","reason":"Melebihi 50 poin pelanggaran","scheduledDate":"2027-01-10"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/student-affairs/discipline-actions", bytes.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST discipline-actions valid seharusnya 201, dapat %d", resp.StatusCode)
	}

	// 3. actionType invalid -> 400
	bad := []byte(`{"studentProfileId":"sp-1","actionType":"WARN","reason":"Test"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/student-affairs/discipline-actions", bytes.NewReader(bad))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("actionType=WARN seharusnya 400, dapat %d", resp.StatusCode)
	}

	// 4. PATCH valid -> 200, not found -> 404
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/student-affairs/discipline-actions/da-1", bytes.NewReader([]byte(`{"status":"RESOLVED","resolutionNotes":"Sudah bertemu orang tua"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH discipline-actions seharusnya 200, dapat %d", resp.StatusCode)
	}

	appNF := newApp(stubDisciplineActionsRepo{notFound: true}, "discipline.manage")
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/student-affairs/discipline-actions/missing", bytes.NewReader([]byte(`{"status":"DELIVERED"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appNF.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("PATCH tidak ditemukan seharusnya 404, dapat %d", resp.StatusCode)
	}
}
