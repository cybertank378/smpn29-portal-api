package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

type stubAcadLookupRepo struct{}

func (stubAcadLookupRepo) GetActiveAcademicYear(_ context.Context) (acadpg.AcademicYearRecord, error) {
	return acadpg.AcademicYearRecord{ID: "ay-1", Name: "2026/2027", ActiveSemester: 2, IsActive: true}, nil
}
func (stubAcadLookupRepo) ListClassesLookup(_ context.Context, _ string) ([]acadpg.LookupClass, error) {
	return []acadpg.LookupClass{{ID: "c-7a", Name: "7A", GradeLevel: 7, AcademicYear: "2026/2027"}}, nil
}
func (stubAcadLookupRepo) ListSubjectsLookup(_ context.Context) ([]acadpg.LookupSubject, error) {
	return []acadpg.LookupSubject{{ID: "s-mtk", Code: "MTK", Name: "Matematika"}}, nil
}

type stubLookupCache struct {
	store map[string][]byte
}

func (c *stubLookupCache) GetBytes(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := c.store[key]
	return v, ok, nil
}
func (c *stubLookupCache) SetBytes(_ context.Context, key string, value []byte, _ time.Duration) error {
	c.store[key] = value
	return nil
}

type stubInUseMasterRepo struct {
	*stubMasterDataRepo
}

func (stubInUseMasterRepo) DeleteClass(_ context.Context, _ string) error {
	return acadpg.ErrAcademicMasterInUse
}
func (stubInUseMasterRepo) DeleteSubject(_ context.Context, _ string) error {
	return acadpg.ErrAcademicMasterInUse
}

func TestMasterLookupAndDeleteInUseConflict(t *testing.T) {
	auth := func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "u-1", Permissions: []string{"curriculum.manage"}})
		return c.Next()
	}

	app := fiber.New()
	cache := &stubLookupCache{store: make(map[string][]byte)}
	RegisterMasterLookupRoutes(app, auth, stubAcadLookupRepo{}, cache)
	RegisterMasterDataRoutes(app, auth, stubInUseMasterRepo{&stubMasterDataRepo{}})

	for _, path := range []string{
		"/api/v1/master/academic-years/active",
		"/api/v1/master/classes",
		"/api/v1/master/subjects",
	} {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 on %s, got %d err=%v", path, resp.StatusCode, err)
		}
		// Second hit serves from cache
		resp, err = app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 cached on %s, got %d err=%v", path, resp.StatusCode, err)
		}
	}

	// Delete master data still in use -> 409 Conflict
	resp, _ := app.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/curriculum/classes/c-7a", nil))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 CLASS_IN_USE, got %d", resp.StatusCode)
	}
	resp, _ = app.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/curriculum/subjects/s-mtk", nil))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 SUBJECT_IN_USE, got %d", resp.StatusCode)
	}
}
