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

type stubTeachingAssignmentsRepo struct {
	dup      bool
	notFound bool
}

func (s stubTeachingAssignmentsRepo) ListTeachingAssignments(_ context.Context, _ string, _ int, _, _ string) ([]acadpg.TeachingAssignment, error) {
	return []acadpg.TeachingAssignment{{ID: "ta-1", AcademicYear: "2026/2027", Semester: 1, TeacherID: "t-1", SubjectID: "s-1", ClassID: "c-1", WeeklyHours: 4}}, nil
}
func (s stubTeachingAssignmentsRepo) CreateTeachingAssignment(_ context.Context, in acadpg.TeachingAssignment) (acadpg.TeachingAssignment, error) {
	if s.dup {
		return acadpg.TeachingAssignment{}, acadpg.ErrTeachingAssignmentDuplicate
	}
	in.ID = "ta-new"
	return in, nil
}
func (s stubTeachingAssignmentsRepo) UpdateTeachingAssignment(_ context.Context, _, _ string, _ int) error {
	if s.notFound {
		return acadpg.ErrTeachingAssignmentNotFound
	}
	return nil
}
func (s stubTeachingAssignmentsRepo) DeleteTeachingAssignment(_ context.Context, _ string) error {
	if s.notFound {
		return acadpg.ErrTeachingAssignmentNotFound
	}
	return nil
}
func (s stubTeachingAssignmentsRepo) GetTeacherWorkloads(_ context.Context, _ string, _ int) ([]acadpg.TeacherWorkloadSummary, error) {
	return []acadpg.TeacherWorkloadSummary{
		{TeacherID: "t-1", TeacherName: "Pak Andi", TotalWeeklyHours: 24, TotalClasses: 6, MeetsMin24Hours: true},
		{TeacherID: "t-2", TeacherName: "Ibu Sari", TotalWeeklyHours: 16, TotalClasses: 4, MeetsMin24Hours: false},
	}, nil
}

func TestTeachingAssignments_RBACAndWorkloads(t *testing.T) {
	newApp := func(repo stubTeachingAssignmentsRepo, perms ...string) *fiber.App {
		app := fiber.New()
		RegisterTeachingAssignmentsRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "u-1", Permissions: perms})
			return c.Next()
		}, repo)
		return app
	}

	// 1. Non-kurikulum -> 403
	appTeacher := newApp(stubTeachingAssignmentsRepo{}, "profile.read")
	resp, err := appTeacher.Test(httptest.NewRequest(http.MethodGet, "/api/v1/curriculum/teaching-assignments", nil))
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("role non-kurikulum seharusnya 403, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 2. Kurikulum: CRUD + workloads
	appCurr := newApp(stubTeachingAssignmentsRepo{}, "curriculum.manage")
	resp, err = appCurr.Test(httptest.NewRequest(http.MethodGet, "/api/v1/curriculum/teaching-assignments?academicYear=2026/2027&semester=1", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET teaching-assignments seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	validBody := []byte(`{"academicYear":"2026/2027","semester":1,"teacherId":"t-1","subjectId":"s-1","classId":"c-1","weeklyHours":4}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/teaching-assignments", bytes.NewReader(validBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = appCurr.Test(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST teaching-assignments seharusnya 201, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 3. Duplikat -> 409
	appDup := newApp(stubTeachingAssignmentsRepo{dup: true}, "curriculum.manage")
	req = httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/teaching-assignments", bytes.NewReader(validBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = appDup.Test(req)
	if err != nil || resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplikat penugasan seharusnya 409, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 4. PATCH & DELETE
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/curriculum/teaching-assignments/ta-1", bytes.NewReader([]byte(`{"weeklyHours":6}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appCurr.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH teaching-assignments seharusnya 200, dapat %d", resp.StatusCode)
	}
	resp, _ = appCurr.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/curriculum/teaching-assignments/ta-1", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE teaching-assignments seharusnya 200, dapat %d", resp.StatusCode)
	}

	// 5. Workloads
	resp, err = appCurr.Test(httptest.NewRequest(http.MethodGet, "/api/v1/curriculum/teacher-workloads?academicYear=2026/2027&semester=1", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET teacher-workloads seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	var wlBody struct {
		Data []acadpg.TeacherWorkloadSummary `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&wlBody)
	_ = resp.Body.Close()
	if len(wlBody.Data) != 2 || !wlBody.Data[0].MeetsMin24Hours || wlBody.Data[1].MeetsMin24Hours {
		t.Fatalf("rekap beban JP tidak sesuai: %+v", wlBody.Data)
	}
}
