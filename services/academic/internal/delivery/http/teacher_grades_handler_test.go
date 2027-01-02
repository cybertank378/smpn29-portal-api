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

type stubTeacherGradesRepo struct {
	assigned bool
}

func (s *stubTeacherGradesRepo) TeacherTeachesClassSubject(_ context.Context, _, _, _ string) (bool, error) {
	return s.assigned, nil
}
func (s *stubTeacherGradesRepo) FindExamGradeScope(_ context.Context, _ string) (string, string, error) {
	return "c-7a", "sub-mtk", nil
}
func (s *stubTeacherGradesRepo) ListTeacherExamGrades(_ context.Context, _ string, _ bool, _, _, _ string, _ int, _ string) ([]acadpg.TeacherExamGradeRecord, error) {
	return []acadpg.TeacherExamGradeRecord{{ID: "eg-1", ExamGradeRow: acadpg.ExamGradeRow{Score: 90, ExamType: "PTS"}}}, nil
}
func (s *stubTeacherGradesRepo) BulkUpsertExamGrades(_ context.Context, _ string, rows []acadpg.ExamGradeRow) (int, error) {
	return len(rows), nil
}
func (s *stubTeacherGradesRepo) UpdateExamGrade(_ context.Context, id, _ string, score float64, notes *string) (acadpg.TeacherExamGradeRecord, error) {
	return acadpg.TeacherExamGradeRecord{ID: id, ExamGradeRow: acadpg.ExamGradeRow{Score: score, Notes: notes}}, nil
}

func TestTeacherExamGrades_ValidationAndAuthorization(t *testing.T) {
	makeApp := func(assigned bool, perms []string) *fiber.App {
		app := fiber.New()
		RegisterTeacherGradesRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "teacher-1", Roles: []string{"TEACHER"}, Permissions: perms})
			return c.Next()
		}, &stubTeacherGradesRepo{assigned: assigned})
		return app
	}

	t.Run("Negative_RejectsScoreOutOfRange", func(t *testing.T) {
		app := makeApp(true, nil)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/teacher/exam-grades", bytes.NewReader([]byte(`{"studentProfileId":"s1","subjectId":"sub-mtk","classId":"c-7a","academicYear":"2026/2027","semester":1,"examType":"PTS","score":105}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, _ := app.Test(req)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("skor 105 seharusnya 400, dapat %d", resp.StatusCode)
		}
	})

	t.Run("Negative_UnassignedTeacherGets403", func(t *testing.T) {
		app := makeApp(false, nil)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/teacher/exam-grades", bytes.NewReader([]byte(`{"studentProfileId":"s1","subjectId":"sub-mtk","classId":"c-7a","academicYear":"2026/2027","semester":1,"examType":"PTS","score":85}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, _ := app.Test(req)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("guru tanpa penugasan seharusnya 403, dapat %d", resp.StatusCode)
		}

		patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/teacher/exam-grades/eg-1", bytes.NewReader([]byte(`{"score":88}`)))
		patchReq.Header.Set("Content-Type", "application/json")
		resp, _ = app.Test(patchReq)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("guru tanpa penugasan patch seharusnya 403, dapat %d", resp.StatusCode)
		}
	})

	t.Run("Positive_AssignedTeacherAndCurriculumManageAllowed", func(t *testing.T) {
		appAssigned := makeApp(true, nil)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/teacher/exam-grades", bytes.NewReader([]byte(`{"studentProfileId":"s1","subjectId":"sub-mtk","classId":"c-7a","academicYear":"2026/2027","semester":1,"examType":"PTS","score":85}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, _ := appAssigned.Test(req)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("guru berpenugasan seharusnya 201, dapat %d", resp.StatusCode)
		}

		appCurr := makeApp(false, []string{"curriculum.manage"})
		patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/teacher/exam-grades/eg-1", bytes.NewReader([]byte(`{"score":92,"notes":"Remedial selesai"}`)))
		patchReq.Header.Set("Content-Type", "application/json")
		resp, _ = appCurr.Test(patchReq)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("pemilik curriculum.manage seharusnya 200, dapat %d", resp.StatusCode)
		}
	})
}
