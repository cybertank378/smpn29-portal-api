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
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

type stubStudentSelfRepo struct {
	stubPortalExtRepo
	lastStudentID string
	registerErr   error
	unregisterErr error
}

func (s *stubStudentSelfRepo) ListAvailableExtracurriculars(_ context.Context, studentProfileID, _ string) ([]acadpg.AvailableExtracurricular, error) {
	s.lastStudentID = studentProfileID
	return []acadpg.AvailableExtracurricular{{ID: "ex-1", Name: "Pramuka", IsJoined: true}}, nil
}

func (s *stubStudentSelfRepo) RegisterStudentExtracurricular(_ context.Context, studentProfileID, extraID, year string) (acadpg.ChildExtracurricular, error) {
	s.lastStudentID = studentProfileID
	if s.registerErr != nil {
		return acadpg.ChildExtracurricular{}, s.registerErr
	}
	return acadpg.ChildExtracurricular{ID: extraID, Name: "Basket", AcademicYear: year, Role: "MEMBER"}, nil
}

func (s *stubStudentSelfRepo) UnregisterStudentExtracurricular(_ context.Context, studentProfileID, _, _ string) error {
	s.lastStudentID = studentProfileID
	return s.unregisterErr
}

func (s *stubStudentSelfRepo) ListChildDisciplinePoints(_ context.Context, studentProfileID string) ([]domain.DisciplinePoint, int64, int64, error) {
	s.lastStudentID = studentProfileID
	return []domain.DisciplinePoint{{ID: "dp-1", StudentProfileID: studentProfileID, PointType: "MERIT", Points: 15}}, 15, 0, nil
}

func (s *stubStudentSelfRepo) ListChildAchievements(_ context.Context, studentProfileID string) ([]acadpg.StudentAchievement, error) {
	s.lastStudentID = studentProfileID
	return []acadpg.StudentAchievement{{ID: "ach-1", StudentProfileID: studentProfileID, Title: "Juara 1 OSN"}}, nil
}

func (s *stubStudentSelfRepo) ListChildExtracurriculars(_ context.Context, studentProfileID string) ([]acadpg.ChildExtracurricular, error) {
	s.lastStudentID = studentProfileID
	return []acadpg.ChildExtracurricular{{ID: "ex-1", Name: "Pramuka", AcademicYear: "2026/2027", Role: "MEMBER"}}, nil
}

func (s *stubStudentSelfRepo) ListStudentLeaveRequests(_ context.Context, studentProfileID, _ string) ([]domain.LeaveRequest, error) {
	s.lastStudentID = studentProfileID
	return []domain.LeaveRequest{{ID: "lr-1", StudentProfileID: studentProfileID, Status: "APPROVED"}}, nil
}

func (s *stubStudentSelfRepo) GetStudentProfileByUserID(_ context.Context, userID string) (domain.StudentProfile, error) {
	if userID != "student-user-1" {
		return domain.StudentProfile{}, errors.New("profil siswa tidak ditemukan")
	}
	className := "8A"
	htName := "Ibu Sari"
	return domain.StudentProfile{
		StudentProfileID:    "sp-1",
		NIS:                 "2026001",
		FullName:            "Budi Santoso",
		Gender:              "L",
		ClassName:           &className,
		HomeroomTeacherName: &htName,
	}, nil
}

func (s *stubStudentSelfRepo) ListStudentSchedulesByUserID(_ context.Context, userID string, dayOfWeek int, academicYear string, semester int) ([]domain.ScheduleItem, error) {
	if userID != "student-user-1" {
		return nil, errors.New("profil siswa tidak ditemukan")
	}
	return []domain.ScheduleItem{
		{ID: "sch-1", AcademicYear: academicYear, Semester: semester, DayOfWeek: dayOfWeek, StartTime: "07:00", EndTime: "08:20"},
	}, nil
}

func (s *stubStudentSelfRepo) FindStudentProfileIDByUserID(_ context.Context, userID string) (string, error) {
	if userID != "student-user-1" {
		return "", errors.New("profil siswa tidak ditemukan")
	}
	return "sp-1", nil
}

func (s *stubStudentSelfRepo) ListStudentAttendances(_ context.Context, _ string, _, _ int) ([]acadpg.AttendanceEntry, error) {
	return []acadpg.AttendanceEntry{
		{Date: "2027-01-02", Status: "PRESENT"},
		{Date: "2027-01-03", Status: "LATE"},
		{Date: "2027-01-04", Status: "SICK"},
		{Date: "2027-01-05", Status: "PERMISSION"},
		{Date: "2027-01-06", Status: "ABSENT"},
	}, nil
}

func TestStudentSelfEndpoints_AntiIDORAnd404(t *testing.T) {
	repo := &stubStudentSelfRepo{}
	newApp := func(userID string) *fiber.App {
		app := fiber.New()
		inject := func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: userID, Roles: []string{"STUDENT"}})
			return c.Next()
		}
		RegisterStudentSelfRoutes(app, inject, repo)
		RegisterPortalExtendedRoutes(app, inject, repo)
		return app
	}

	// 1. Akun siswa valid -> 200 & summary presensi lengkap
	appOK := newApp("student-user-1")
	for _, path := range []string{
		"/api/v1/student/profile",
		"/api/v1/student/schedules?dayOfWeek=1&academicYear=2026/2027&semester=1",
		"/api/v1/student/grades?academicYear=2026/2027&semester=1&examType=PTS",
		"/api/v1/student/discipline-points?studentId=other-student",
		"/api/v1/student/achievements?studentId=other-student",
		"/api/v1/student/extracurriculars?studentId=other-student",
		"/api/v1/student/leave-requests?status=APPROVED&studentId=other-student",
	} {
		repo.lastStudentID = ""
		resp, err := appOK.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s seharusnya 200, dapat err=%v status=%d", path, err, resp.StatusCode)
		}
		if repo.lastStudentID != "" && repo.lastStudentID != "sp-1" {
			t.Fatalf("anti-IDOR gagal pada %s: query menggunakan studentId=%s", path, repo.lastStudentID)
		}
		_ = resp.Body.Close()
	}

	respInvalidStatus, _ := appOK.Test(httptest.NewRequest(http.MethodGet, "/api/v1/student/leave-requests?status=UNKNOWN", nil))
	_ = respInvalidStatus.Body.Close()
	if respInvalidStatus.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=UNKNOWN seharusnya 400, dapat %d", respInvalidStatus.StatusCode)
	}

	resp, err := appOK.Test(httptest.NewRequest(http.MethodGet, "/api/v1/student/attendances", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/student/attendances seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	var attBody struct {
		Success bool `json:"success"`
		Meta    struct {
			Year    int                      `json:"year"`
			Month   int                      `json:"month"`
			Summary domain.AttendanceSummary `json:"summary"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&attBody); err != nil {
		t.Fatalf("gagal decode attendance response: %v", err)
	}
	_ = resp.Body.Close()
	if attBody.Meta.Year == 0 || attBody.Meta.Month == 0 {
		t.Fatalf("default year/month tidak terisi: %+v", attBody.Meta)
	}
	if attBody.Meta.Summary.Present != 1 || attBody.Meta.Summary.Late != 1 || attBody.Meta.Summary.Sick != 1 || attBody.Meta.Summary.Permission != 1 || attBody.Meta.Summary.Absent != 1 {
		t.Fatalf("ringkasan presensi tidak sesuai: %+v", attBody.Meta.Summary)
	}

	// 2. Validasi dayOfWeek invalid -> 400
	resp, _ = appOK.Test(httptest.NewRequest(http.MethodGet, "/api/v1/student/schedules?dayOfWeek=9", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("dayOfWeek=9 seharusnya 400, dapat %d", resp.StatusCode)
	}

	// 3. Akun bukan siswa / profil belum tertaut -> 404 pada seluruh endpoint
	appUnlinked := newApp("non-student-user")
	for _, path := range []string{
		"/api/v1/student/profile",
		"/api/v1/student/schedules",
		"/api/v1/student/attendances",
		"/api/v1/student/grades",
		"/api/v1/student/discipline-points",
		"/api/v1/student/achievements",
		"/api/v1/student/extracurriculars",
		"/api/v1/student/extracurriculars/available",
		"/api/v1/student/leave-requests",
	} {
		resp, err := appUnlinked.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil || resp.StatusCode != http.StatusNotFound {
			t.Fatalf("akun tanpa profil siswa GET %s seharusnya 404, dapat err=%v status=%d", path, err, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}
}

func TestStudentExtracurricularSelfRegistration(t *testing.T) {
	newApp := func(repo *stubStudentSelfRepo) *fiber.App {
		app := fiber.New()
		RegisterStudentSelfRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "student-user-1", Roles: []string{"STUDENT"}})
			return c.Next()
		}, repo)
		return app
	}

	// 1. Available -> 200
	appOK := newApp(&stubStudentSelfRepo{})
	resp, err := appOK.Test(httptest.NewRequest(http.MethodGet, "/api/v1/student/extracurriculars/available?academicYear=2026/2027", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("available seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 2. Register success -> 201
	payload := []byte(`{"extracurricularId":"ex-2","academicYear":"2026/2027"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/student/extracurriculars/register", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err = appOK.Test(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("register sukses seharusnya 201, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 3. Duplicate -> 409, Max -> 400, Inactive -> 400, NotFound -> 404
	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"Duplicate", acadpg.ErrExtracurricularAlreadyRegistered, http.StatusConflict},
		{"MaxReached", acadpg.ErrExtracurricularMaxReached, http.StatusBadRequest},
		{"Inactive", acadpg.ErrExtracurricularInactive, http.StatusBadRequest},
		{"NotFound", acadpg.ErrExtracurricularNotFound, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := newApp(&stubStudentSelfRepo{registerErr: tc.err})
			r := httptest.NewRequest(http.MethodPost, "/api/v1/student/extracurriculars/register", bytes.NewReader(payload))
			r.Header.Set("Content-Type", "application/json")
			resp, err := app.Test(r)
			if err != nil || resp.StatusCode != tc.wantStatus {
				t.Fatalf("%s seharusnya %d, dapat err=%v status=%d", tc.name, tc.wantStatus, err, resp.StatusCode)
			}
			_ = resp.Body.Close()
		})
	}

	// 4. Unregister success -> 200
	resp, err = appOK.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/student/extracurriculars/ex-2/unregister?academicYear=2026/2027", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("unregister sukses seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 5. Unregister not registered -> 404
	appNotMember := newApp(&stubStudentSelfRepo{unregisterErr: acadpg.ErrExtracurricularMembershipNotFound})
	resp, err = appNotMember.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/student/extracurriculars/ex-9/unregister", nil))
	if err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unregister tidak terdaftar seharusnya 404, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()
}
