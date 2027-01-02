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
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

type stubStudentEventsRepo struct {
	notFound bool
}

func (stubStudentEventsRepo) ListStudentEvents(_ context.Context, _, _ string) ([]acadpg.StudentEvent, error) {
	return []acadpg.StudentEvent{{ID: "ev-1", Title: "LDKS 2027", Organizer: "OSIS", EventDate: "2027-02-10", Status: "APPROVED"}}, nil
}
func (stubStudentEventsRepo) CreateStudentEvent(_ context.Context, _ string, in acadpg.StudentEvent) (acadpg.StudentEvent, error) {
	in.ID = "ev-new"
	return in, nil
}
func (s stubStudentEventsRepo) UpdateStudentEvent(_ context.Context, _ string, _ acadpg.StudentEvent) error {
	if s.notFound {
		return acadpg.ErrStudentEventNotFound
	}
	return nil
}
func (s stubStudentEventsRepo) DeleteStudentEvent(_ context.Context, _ string) error {
	if s.notFound {
		return acadpg.ErrStudentEventNotFound
	}
	return nil
}
func (stubStudentEventsRepo) GetStudentAffairsOverview(_ context.Context, today string) (acadpg.StudentAffairsOverview, error) {
	return acadpg.StudentAffairsOverview{
		AttendanceToday:           domain.AttendanceSummary{Date: today, Present: 810, Late: 12},
		PendingLeaveRequests:      4,
		ActiveWatchlistStudents:   3,
		OpenCounselingReferrals:   2,
		TotalAchievementsThisYear: 18,
		UpcomingEventsCount:       5,
	}, nil
}

func TestStudentEvents_CRUDAndOverview(t *testing.T) {
	newApp := func(repo stubStudentEventsRepo, perms ...string) *fiber.App {
		app := fiber.New()
		RegisterStudentEventsRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "sa-1", Permissions: perms})
			return c.Next()
		}, repo)
		return app
	}

	app := newApp(stubStudentEventsRepo{}, "students.manage")
	// 1. GET events & overview -> 200
	for _, path := range []string{"/api/v1/student-affairs/events?organizer=OSIS", "/api/v1/student-affairs/overview"} {
		resp, _ := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s seharusnya 200, dapat %d", path, resp.StatusCode)
		}
	}

	// 2. POST/PATCH/DELETE events -> 201/200
	valid := []byte(`{"title":"Class Meeting","organizer":"OSIS","eventDate":"2027-06-15","budgetEstimate":2500000}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/student-affairs/events", bytes.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ := app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST events seharusnya 201, dapat %d", resp.StatusCode)
	}

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/student-affairs/events/ev-1", bytes.NewReader([]byte(`{"status":"APPROVED"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH events seharusnya 200, dapat %d", resp.StatusCode)
	}

	resp, _ = app.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/student-affairs/events/ev-1", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE events seharusnya 200, dapat %d", resp.StatusCode)
	}

	// 3. Tanpa izin pada overview & mutasi -> 403
	appDenied := newApp(stubStudentEventsRepo{}, "profile.read")
	resp, _ = appDenied.Test(httptest.NewRequest(http.MethodGet, "/api/v1/student-affairs/overview", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("overview tanpa students.manage seharusnya 403, dapat %d", resp.StatusCode)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/student-affairs/events", bytes.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appDenied.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST events tanpa izin seharusnya 403, dapat %d", resp.StatusCode)
	}

	// 4. extracurriculars.manage boleh membuat event
	appExtra := newApp(stubStudentEventsRepo{}, "extracurriculars.manage")
	req = httptest.NewRequest(http.MethodPost, "/api/v1/student-affairs/events", bytes.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appExtra.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST events dengan extracurriculars.manage seharusnya 201, dapat %d", resp.StatusCode)
	}
}
