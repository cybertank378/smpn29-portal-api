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

type stubExamSchedulesRepo struct {
	conflict bool
	notFound bool
}

func (s stubExamSchedulesRepo) ListExamSchedules(_ context.Context, _ string, _ int, _ string, _ int, _ string) ([]acadpg.ExamSchedule, error) {
	return []acadpg.ExamSchedule{{ID: "es-1", ExamType: "PTS", GradeLevel: 8}}, nil
}
func (s stubExamSchedulesRepo) HasExamScheduleConflict(_ context.Context, _, _, _, _, _, _ string) (bool, error) {
	return s.conflict, nil
}
func (s stubExamSchedulesRepo) CreateExamSchedule(_ context.Context, in acadpg.ExamSchedule) (acadpg.ExamSchedule, error) {
	in.ID = "es-new"
	return in, nil
}
func (s stubExamSchedulesRepo) UpdateExamSchedule(_ context.Context, _ string, _ acadpg.ExamSchedule) error {
	if s.notFound {
		return acadpg.ErrExamScheduleNotFound
	}
	return nil
}
func (s stubExamSchedulesRepo) DeleteExamSchedule(_ context.Context, _ string) error {
	if s.notFound {
		return acadpg.ErrExamScheduleNotFound
	}
	return nil
}

func TestExamSchedules_ConflictAndValidation(t *testing.T) {
	newApp := func(repo stubExamSchedulesRepo, perms ...string) *fiber.App {
		app := fiber.New()
		RegisterExamSchedulesRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "u-1", Permissions: perms})
			return c.Next()
		}, repo)
		return app
	}

	valid := []byte(`{"academicYear":"2026/2027","semester":1,"examType":"PTS","gradeLevel":8,"subjectId":"sub-1","examDate":"2027-03-10","startTime":"07:30","endTime":"09:30","roomName":"R-01","proctorTeacherId":"t-1"}`)

	// 1. Sukses GET/POST/PATCH/DELETE -> 200/201
	appOK := newApp(stubExamSchedulesRepo{}, "schedules.manage")
	resp, _ := appOK.Test(httptest.NewRequest(http.MethodGet, "/api/v1/curriculum/exam-schedules?examType=PTS&gradeLevel=8", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET exam-schedules seharusnya 200, dapat %d", resp.StatusCode)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/exam-schedules", bytes.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appOK.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST exam-schedules valid seharusnya 201, dapat %d", resp.StatusCode)
	}

	// 2. Validasi examType invalid -> 400
	badType := []byte(`{"academicYear":"2026/2027","semester":1,"examType":"QUIZ","gradeLevel":8,"subjectId":"sub-1","examDate":"2027-03-10","startTime":"07:30","endTime":"09:30"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/exam-schedules", bytes.NewReader(badType))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appOK.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("examType=QUIZ seharusnya 400, dapat %d", resp.StatusCode)
	}

	// 3. Bentrok ruang / pengawas -> 409 EXAM_SCHEDULE_CONFLICT (POST & PATCH)
	appConflict := newApp(stubExamSchedulesRepo{conflict: true}, "schedules.manage")
	req = httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/exam-schedules", bytes.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appConflict.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("POST bentrok ruang/pengawas seharusnya 409, dapat %d", resp.StatusCode)
	}

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/curriculum/exam-schedules/es-1", bytes.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appConflict.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("PATCH bentrok ruang/pengawas seharusnya 409, dapat %d", resp.StatusCode)
	}

	// 4. Non-schedules.manage -> 403
	appDenied := newApp(stubExamSchedulesRepo{}, "profile.read")
	req = httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/exam-schedules", bytes.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appDenied.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("mutasi tanpa schedules.manage seharusnya 403, dapat %d", resp.StatusCode)
	}
}
