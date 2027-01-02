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

type stubExtraRecordsRepo struct{}

func (stubExtraRecordsRepo) ListExtracurricularAttendances(_ context.Context, _, _ string, _, _ int) ([]acadpg.ExtracurricularAttendance, error) {
	return []acadpg.ExtracurricularAttendance{{ID: "ea-1", Status: "PRESENT"}}, nil
}
func (stubExtraRecordsRepo) UpsertExtracurricularAttendancesBatch(_ context.Context, _, _, _ string, items []acadpg.ExtracurricularAttendance) (int, error) {
	return len(items), nil
}
func (stubExtraRecordsRepo) ListExtracurricularGrades(_ context.Context, _, _ string, _ int) ([]acadpg.ExtracurricularGrade, error) {
	return []acadpg.ExtracurricularGrade{{ID: "eg-1", Predicate: "A", Description: "Sangat baik"}}, nil
}
func (stubExtraRecordsRepo) UpsertExtracurricularGradesBatch(_ context.Context, _, _ string, _ int, _ string, items []acadpg.ExtracurricularGrade) (int, error) {
	return len(items), nil
}

func TestExtracurricularRecords_PredicateAndBatch(t *testing.T) {
	newApp := func(perms ...string) *fiber.App {
		app := fiber.New()
		RegisterExtracurricularRecordsRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "sa-1", Permissions: perms})
			return c.Next()
		}, stubExtraRecordsRepo{})
		return app
	}

	// 1. Tanpa izin extracurriculars.manage -> 403
	appDenied := newApp("profile.read")
	resp, _ := appDenied.Test(httptest.NewRequest(http.MethodGet, "/api/v1/student-affairs/extracurriculars/ex-1/grades", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("tanpa izin seharusnya 403, dapat %d", resp.StatusCode)
	}

	app := newApp("extracurriculars.manage")

	// 2. Presensi GET & POST batch -> 200
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/student-affairs/extracurriculars/ex-1/attendances?date=2027-01-02", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET attendances seharusnya 200, dapat %d", resp.StatusCode)
	}

	attBatch := []byte(`{"sessionDate":"2027-01-02","items":[{"studentProfileId":"sp-1","status":"PRESENT"},{"studentProfileId":"sp-2","status":"SICK"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/student-affairs/extracurriculars/ex-1/attendances/batch", bytes.NewReader(attBatch))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST attendances batch seharusnya 200, dapat %d", resp.StatusCode)
	}

	// 3. Predikat nilai batch valid -> 200, invalid -> 400
	gradeValid := []byte(`{"academicYear":"2026/2027","semester":1,"items":[{"studentProfileId":"sp-1","predicate":"A","description":"Aktif dan berprestasi"}]}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/student-affairs/extracurriculars/ex-1/grades/batch", bytes.NewReader(gradeValid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST grades batch valid seharusnya 200, dapat %d", resp.StatusCode)
	}

	gradeInvalid := []byte(`{"academicYear":"2026/2027","semester":1,"items":[{"studentProfileId":"sp-1","predicate":"E","description":"Invalid"}]}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/student-affairs/extracurriculars/ex-1/grades/batch", bytes.NewReader(gradeInvalid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("predicate=E seharusnya 400, dapat %d", resp.StatusCode)
	}
}
