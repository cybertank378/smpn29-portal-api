package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

type stubTUMutationsRepo struct {
	dupStudent bool
	notFound   bool
}

func (s stubTUMutationsRepo) CreateStudent(_ context.Context, in opspg.CreateStudentInput) (domain.StudentRecord, error) {
	if s.dupStudent {
		return domain.StudentRecord{}, opspg.ErrStudentDuplicate
	}
	return domain.StudentRecord{ID: "sp-new", NIS: in.NIS, Gender: in.Gender, Status: "ACTIVE"}, nil
}
func (s stubTUMutationsRepo) CreateStaff(_ context.Context, in opspg.CreateStaffInput) (domain.StaffRecord, error) {
	return domain.StaffRecord{ID: "st-new", EmploymentStatus: in.EmploymentStatus}, nil
}
func (s stubTUMutationsRepo) ListStudentMutations(_ context.Context, _ string, _ int, _ domain.Pagination) ([]opspg.StudentMutation, int, error) {
	return []opspg.StudentMutation{{ID: "m-1", StudentProfileID: "sp-1", MutationType: "OUT", MutationDate: "2027-01-02"}}, 1, nil
}
func (s stubTUMutationsRepo) CreateStudentMutation(_ context.Context, _ string, in opspg.StudentMutation) (opspg.StudentMutation, error) {
	if s.notFound {
		return opspg.StudentMutation{}, opspg.ErrStudentProfileNotFound
	}
	in.ID = "m-new"
	return in, nil
}

func TestTUMutations_RBACAndValidation(t *testing.T) {
	newApp := func(repo stubTUMutationsRepo, perms ...string) *fiber.App {
		app := fiber.New()
		RegisterTUMutationsRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "tu-1", Permissions: perms})
			return c.Next()
		}, repo)
		return app
	}

	// 1. Non-TU -> 403
	appDenied := newApp(stubTUMutationsRepo{}, "profile.read")
	resp, _ := appDenied.Test(httptest.NewRequest(http.MethodGet, "/api/v1/administration/mutations", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-TU seharusnya 403, dapat %d", resp.StatusCode)
	}

	// 2. Tambah siswa satuan: 201, duplikat 409, gender invalid 400
	appTU := newApp(stubTUMutationsRepo{}, "students.manage", "staff.manage")
	stuOK := []byte(`{"userId":"u-1","nis":"2027001","gender":"L"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/administration/students", bytes.NewReader(stuOK))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTU.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST students seharusnya 201, dapat %d", resp.StatusCode)
	}

	stuBad := []byte(`{"userId":"u-1","nis":"2027001","gender":"X"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/administration/students", bytes.NewReader(stuBad))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTU.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("gender=X seharusnya 400, dapat %d", resp.StatusCode)
	}

	appDup := newApp(stubTUMutationsRepo{dupStudent: true}, "students.manage")
	req = httptest.NewRequest(http.MethodPost, "/api/v1/administration/students", bytes.NewReader(stuOK))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appDup.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplikat siswa seharusnya 409, dapat %d", resp.StatusCode)
	}

	// 3. Tambah GTK satuan -> 201
	staffOK := []byte(`{"userId":"u-2","employmentStatus":"PNS","positionTitle":"Guru IPA"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/administration/staff", bytes.NewReader(staffOK))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTU.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST staff seharusnya 201, dapat %d", resp.StatusCode)
	}

	// 4. Mutasi GET & POST -> 200/201, invalid type -> 400, student not found -> 404
	resp, _ = appTU.Test(httptest.NewRequest(http.MethodGet, "/api/v1/administration/mutations?mutationType=OUT&year=2027", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET mutations seharusnya 200, dapat %d", resp.StatusCode)
	}

	mutOK := []byte(`{"studentProfileId":"sp-1","mutationType":"OUT","mutationDate":"2027-01-02","originOrDestinationSchool":"SMPN 1"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/administration/mutations", bytes.NewReader(mutOK))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTU.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST mutations valid seharusnya 201, dapat %d", resp.StatusCode)
	}

	mutBad := []byte(`{"studentProfileId":"sp-1","mutationType":"MOVE","mutationDate":"2027-01-02"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/administration/mutations", bytes.NewReader(mutBad))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTU.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("mutationType=MOVE seharusnya 400, dapat %d", resp.StatusCode)
	}

	appNF := newApp(stubTUMutationsRepo{notFound: true}, "students.manage")
	req = httptest.NewRequest(http.MethodPost, "/api/v1/administration/mutations", bytes.NewReader(mutOK))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appNF.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST mutations siswa tidak ada seharusnya 404, dapat %d", resp.StatusCode)
	}
}
