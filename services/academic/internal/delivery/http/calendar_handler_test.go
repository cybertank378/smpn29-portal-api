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

type stubCalendarRepo struct{}

func (s *stubCalendarRepo) ListCalendarEvents(_ context.Context, _ string, _, _ int, _ string) ([]acadpg.CalendarEvent, error) {
	return []acadpg.CalendarEvent{{ID: "cal-1", Title: "Libur Semester", Category: "HOLIDAY"}}, nil
}
func (s *stubCalendarRepo) CreateCalendarEvent(_ context.Context, _ string, input acadpg.CalendarEvent) (acadpg.CalendarEvent, error) {
	input.ID = "cal-new"
	return input, nil
}
func (s *stubCalendarRepo) UpdateCalendarEvent(_ context.Context, id string, input acadpg.CalendarEvent) (acadpg.CalendarEvent, error) {
	input.ID = id
	return input, nil
}
func (s *stubCalendarRepo) DeleteCalendarEvent(_ context.Context, _ string) error { return nil }

func TestAcademicCalendar_RBACAndValidation(t *testing.T) {
	makeApp := func(perms []string) *fiber.App {
		app := fiber.New()
		RegisterCalendarRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "u-1", Permissions: perms})
			return c.Next()
		}, &stubCalendarRepo{})
		return app
	}

	appTeacher := makeApp([]string{"dashboard.view"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/calendar", bytes.NewReader([]byte(`{"academicYear":"2026/2027","title":"PTS","category":"EXAM","startDate":"2027-03-01","endDate":"2027-03-05"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ := appTeacher.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("role non-kurikulum seharusnya 403, dapat %d", resp.StatusCode)
	}

	appCurr := makeApp([]string{"curriculum.manage"})
	badCat := httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/calendar", bytes.NewReader([]byte(`{"academicYear":"2026/2027","title":"Invalid","category":"UNKNOWN","startDate":"2027-03-01","endDate":"2027-03-05"}`)))
	badCat.Header.Set("Content-Type", "application/json")
	resp, _ = appCurr.Test(badCat)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("category invalid seharusnya 400, dapat %d", resp.StatusCode)
	}

	good := httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/calendar", bytes.NewReader([]byte(`{"academicYear":"2026/2027","title":"PTS Ganjil","category":"EXAM","startDate":"2026-09-14","endDate":"2026-09-18"}`)))
	good.Header.Set("Content-Type", "application/json")
	resp, _ = appCurr.Test(good)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create kalender sah seharusnya 201, dapat %d", resp.StatusCode)
	}
}
