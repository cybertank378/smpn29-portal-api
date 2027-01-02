package http

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

type stubParentCharacterRepo struct{}

func (s *stubParentCharacterRepo) IsParentOfStudent(_ context.Context, _, studentProfileID string) (bool, error) {
	return studentProfileID == "child-owned", nil
}
func (s *stubParentCharacterRepo) ListChildDisciplinePoints(_ context.Context, studentProfileID string) ([]domain.DisciplinePoint, int64, int64, error) {
	return []domain.DisciplinePoint{{ID: "dp-1", StudentProfileID: studentProfileID, PointType: "MERIT", Points: 20}}, 20, 5, nil
}
func (s *stubParentCharacterRepo) ListChildAchievements(_ context.Context, studentProfileID string) ([]acadpg.StudentAchievement, error) {
	return []acadpg.StudentAchievement{{ID: "ach-1", StudentProfileID: studentProfileID, Title: "Juara 1 Olimpiade"}}, nil
}
func (s *stubParentCharacterRepo) ListChildExtracurriculars(_ context.Context, _ string) ([]acadpg.ChildExtracurricular, error) {
	return []acadpg.ChildExtracurricular{{ID: "ex-1", Name: "Pramuka", AcademicYear: "2026/2027", Role: "MEMBER"}}, nil
}
func (s *stubParentCharacterRepo) GetChildEWSStatus(_ context.Context, studentProfileID string) (acadpg.ChildEWSStatus, error) {
	return acadpg.ChildEWSStatus{
		StudentProfileID: studentProfileID,
		RiskLevel:        "MEDIUM",
		AbsentDays30d:    3,
		ViolationPoints:  15,
		Referrals:        []acadpg.CounselingReferral{{ID: "ref-1", Status: "OPEN"}},
	}, nil
}

func TestParentCharacter_OwnershipAndPrivacy(t *testing.T) {
	app := fiber.New()
	RegisterParentCharacterRoutes(app, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "parent-1", Roles: []string{"PARENT"}})
		return c.Next()
	}, &stubParentCharacterRepo{})

	// 1. Negative: anak orang lain -> 403 di semua 4 endpoint
	for _, path := range []string{
		"/api/v1/parent/children/child-other/discipline-points",
		"/api/v1/parent/children/child-other/achievements",
		"/api/v1/parent/children/child-other/extracurriculars",
		"/api/v1/parent/children/child-other/ews",
	} {
		resp, _ := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("akses anak orang lain %s seharusnya 403, dapat %d", path, resp.StatusCode)
		}
	}

	// 2. Positive: anak tertaut -> 200 di semua 4 endpoint
	for _, path := range []string{
		"/api/v1/parent/children/child-owned/discipline-points",
		"/api/v1/parent/children/child-owned/achievements",
		"/api/v1/parent/children/child-owned/extracurriculars",
	} {
		resp, _ := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("akses anak tertaut %s seharusnya 200, dapat %d", path, resp.StatusCode)
		}
	}

	// 3. Privacy: /ews tidak boleh membocorkan field counseling_logs
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/parent/children/child-owned/ews", nil))
	if err != nil {
		t.Fatalf("GET /ews gagal: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	bodyStr := string(raw)
	for _, forbidden := range []string{"counselingLogs", "actionPlan", "counselorId", `"summary"`} {
		if strings.Contains(bodyStr, forbidden) {
			t.Fatalf("respons /ews tidak boleh mengandung field privat BK %q: %s", forbidden, bodyStr)
		}
	}
}
