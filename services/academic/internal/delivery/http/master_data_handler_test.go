package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

type stubMasterDataRepo struct {
	promotedCount int64
	lastPromote   acadpg.PromoteClassesInput
	notFound      bool
}

func (s *stubMasterDataRepo) ListAcademicYears(_ context.Context) ([]acadpg.AcademicYearRecord, error) {
	return []acadpg.AcademicYearRecord{{ID: "ay-1", Name: "2026/2027", ActiveSemester: 1, IsActive: true}}, nil
}
func (s *stubMasterDataRepo) CreateAcademicYear(_ context.Context, input acadpg.AcademicYearRecord) (acadpg.AcademicYearRecord, error) {
	input.ID = "ay-2"
	return input, nil
}
func (s *stubMasterDataRepo) ActivateAcademicYear(_ context.Context, id string, semester int) (acadpg.AcademicYearRecord, error) {
	if s.notFound {
		return acadpg.AcademicYearRecord{}, errors.New("not found")
	}
	return acadpg.AcademicYearRecord{ID: id, Name: "2026/2027", ActiveSemester: semester, IsActive: true}, nil
}
func (s *stubMasterDataRepo) ListClasses(_ context.Context, _ string) ([]acadpg.ClassRecord, error) {
	return []acadpg.ClassRecord{{ID: "c-7a", Name: "7A", GradeLevel: 7, AcademicYear: "2026/2027"}}, nil
}
func (s *stubMasterDataRepo) CreateClass(_ context.Context, input acadpg.ClassRecord) (acadpg.ClassRecord, error) {
	input.ID = "c-new"
	return input, nil
}
func (s *stubMasterDataRepo) UpdateClass(_ context.Context, id string, input acadpg.ClassRecord) (acadpg.ClassRecord, error) {
	input.ID = id
	return input, nil
}
func (s *stubMasterDataRepo) DeleteClass(_ context.Context, _ string) error { return nil }
func (s *stubMasterDataRepo) ListSubjects(_ context.Context, _ bool) ([]acadpg.SubjectRecord, error) {
	return []acadpg.SubjectRecord{{ID: "sub-1", Code: "MTK", Name: "Matematika", IsActive: true}}, nil
}
func (s *stubMasterDataRepo) CreateSubject(_ context.Context, input acadpg.SubjectRecord) (acadpg.SubjectRecord, error) {
	input.ID = "sub-new"
	return input, nil
}
func (s *stubMasterDataRepo) UpdateSubject(_ context.Context, id string, input acadpg.SubjectRecord) (acadpg.SubjectRecord, error) {
	input.ID = id
	return input, nil
}
func (s *stubMasterDataRepo) DeleteSubject(_ context.Context, _ string) error { return nil }
func (s *stubMasterDataRepo) PromoteOrGraduateClass(_ context.Context, input acadpg.PromoteClassesInput) (int64, error) {
	s.lastPromote = input
	return s.promotedCount, nil
}

func newMasterDataTestApp(repo *stubMasterDataRepo, roles, perms []string) *fiber.App {
	app := fiber.New()
	RegisterMasterDataRoutes(app, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:          "user-1",
			Roles:       roles,
			Permissions: perms,
		})
		return c.Next()
	}, repo)
	return app
}

func TestMasterData_RBACAndCRUD(t *testing.T) {
	t.Run("Negative_NonCurriculumRoleGets403OnMutations", func(t *testing.T) {
		repo := &stubMasterDataRepo{}
		app := newMasterDataTestApp(repo, []string{"TEACHER"}, []string{"dashboard.view", "journals.write"})

		reqs := []*http.Request{
			httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/academic-years", bytes.NewReader([]byte(`{"name":"2027/2028"}`))),
			httptest.NewRequest(http.MethodPatch, "/api/v1/curriculum/academic-years/ay-1/activate", bytes.NewReader([]byte(`{"activeSemester":2}`))),
			httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/classes", bytes.NewReader([]byte(`{"name":"7B","gradeLevel":7,"academicYear":"2026/2027"}`))),
			httptest.NewRequest(http.MethodDelete, "/api/v1/curriculum/classes/c-7a", nil),
			httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/subjects", bytes.NewReader([]byte(`{"code":"IPA","name":"IPA"}`))),
			httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/classes/promote", bytes.NewReader([]byte(`{"sourceClassId":"c-7a","targetClassId":"c-8a"}`))),
		}
		for _, req := range reqs {
			req.Header.Set("Content-Type", "application/json")
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("request %s %s gagal: %v", req.Method, req.URL.Path, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("diharapkan 403 untuk %s %s, dapat %d", req.Method, req.URL.Path, resp.StatusCode)
			}
		}
	})

	t.Run("Positive_CurriculumCanActivateYearAndPromoteClass", func(t *testing.T) {
		repo := &stubMasterDataRepo{promotedCount: 32}
		app := newMasterDataTestApp(repo, []string{"VICE_PRINCIPAL_CURRICULUM"}, []string{"curriculum.manage"})

		// Activate academic year
		actReq := httptest.NewRequest(http.MethodPatch, "/api/v1/curriculum/academic-years/ay-1/activate", bytes.NewReader([]byte(`{"activeSemester":2}`)))
		actReq.Header.Set("Content-Type", "application/json")
		actResp, err := app.Test(actReq)
		if err != nil {
			t.Fatalf("activate gagal: %v", err)
		}
		_ = actResp.Body.Close()
		if actResp.StatusCode != http.StatusOK {
			t.Fatalf("diharapkan 200 saat aktivasi tahun ajaran, dapat %d", actResp.StatusCode)
		}

		// Promote class
		promReq := httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/classes/promote", bytes.NewReader([]byte(`{"sourceClassId":"c-7a","targetClassId":"c-8a","graduate":false}`)))
		promReq.Header.Set("Content-Type", "application/json")
		promResp, err := app.Test(promReq)
		if err != nil {
			t.Fatalf("promote gagal: %v", err)
		}
		defer func() { _ = promResp.Body.Close() }()
		if promResp.StatusCode != http.StatusOK {
			t.Fatalf("diharapkan 200 saat promote kelas, dapat %d", promResp.StatusCode)
		}
		var env struct {
			Success bool `json:"success"`
			Data    struct {
				Affected int64 `json:"affected"`
			} `json:"data"`
		}
		if err := json.NewDecoder(promResp.Body).Decode(&env); err != nil {
			t.Fatalf("decode respons gagal: %v", err)
		}
		if !env.Success || env.Data.Affected != 32 {
			t.Fatalf("respons promote tidak sesuai: %+v", env)
		}
	})

	t.Run("Negative_RejectsInvalidGradeLevelAndSameClassPromote", func(t *testing.T) {
		repo := &stubMasterDataRepo{}
		app := newMasterDataTestApp(repo, []string{"VICE_PRINCIPAL_CURRICULUM"}, []string{"curriculum.manage"})

		badClass := httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/classes", bytes.NewReader([]byte(`{"name":"10A","gradeLevel":10,"academicYear":"2026/2027"}`)))
		badClass.Header.Set("Content-Type", "application/json")
		resp, _ := app.Test(badClass)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("gradeLevel 10 seharusnya 400, dapat %d", resp.StatusCode)
		}

		samePromote := httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/classes/promote", bytes.NewReader([]byte(`{"sourceClassId":"c-7a","targetClassId":"c-7a","graduate":false}`)))
		samePromote.Header.Set("Content-Type", "application/json")
		resp, _ = app.Test(samePromote)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("promote ke kelas sama seharusnya 400, dapat %d", resp.StatusCode)
		}
	})
}
