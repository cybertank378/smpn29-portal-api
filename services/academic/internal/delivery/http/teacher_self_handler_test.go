package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

type stubTeacherSelfRepo struct{}

func (s stubTeacherSelfRepo) GetTeacherProfileByUserID(_ context.Context, userID string) (acadpg.TeacherProfile, error) {
	if userID != "teacher-1" {
		return acadpg.TeacherProfile{}, errors.New("profil GTK guru tidak ditemukan")
	}
	nip := "198001012005011001"
	pos := "Guru Matematika"
	return acadpg.TeacherProfile{
		UserID:           userID,
		NIP:              &nip,
		FullName:         "Pak Andi",
		PositionTitle:    &pos,
		EmploymentStatus: "PNS",
		TotalClasses:     3,
		TotalSubjects:    1,
	}, nil
}

func (s stubTeacherSelfRepo) ListTeacherSchedulesByUserID(_ context.Context, teacherID string, dayOfWeek int, academicYear string, semester int) ([]domain.ScheduleItem, error) {
	return []domain.ScheduleItem{
		{ID: "sch-1", TeacherID: teacherID, DayOfWeek: dayOfWeek, AcademicYear: academicYear, Semester: semester, StartTime: "07:00", EndTime: "08:20"},
	}, nil
}

func (s stubTeacherSelfRepo) ListTeacherClassesByUserID(_ context.Context, _ string) ([]acadpg.TeacherClassAssignment, error) {
	return []acadpg.TeacherClassAssignment{
		{ClassID: "class-8a", ClassName: "8A", SubjectID: "sub-mtk", SubjectName: "Matematika", AcademicYear: "2026/2027", Semester: 1},
	}, nil
}

func (s stubTeacherSelfRepo) IsTeacherAssignedToClass(_ context.Context, teacherID, classID string) (bool, error) {
	return teacherID == "teacher-1" && classID == "class-8a", nil
}

func (s stubTeacherSelfRepo) ListClassActiveStudents(_ context.Context, classID string) ([]domain.HomeroomStudent, error) {
	return []domain.HomeroomStudent{
		{ID: "sp-1", NIS: "1001", FullName: "Ani", Gender: "P", ClassID: &classID, Status: "ACTIVE"},
	}, nil
}

func TestTeacherSelfEndpoints_AuthorizationAndFilters(t *testing.T) {
	newApp := func(userID string, perms ...string) *fiber.App {
		app := fiber.New()
		RegisterTeacherSelfRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
				ID:          userID,
				Roles:       []string{"TEACHER"},
				Permissions: perms,
			})
			return c.Next()
		}, stubTeacherSelfRepo{})
		return app
	}

	app := newApp("teacher-1")

	// 1. Profile, schedules, classes -> 200
	for _, path := range []string{
		"/api/v1/teacher/profile",
		"/api/v1/teacher/schedules?dayOfWeek=1&academicYear=2026/2027&semester=1",
		"/api/v1/teacher/classes",
		"/api/v1/teacher/classes/class-8a/students",
	} {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s seharusnya 200, dapat err=%v status=%d", path, err, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}

	// 2. Filter tidak valid -> 400
	for _, path := range []string{
		"/api/v1/teacher/schedules?dayOfWeek=8",
		"/api/v1/teacher/schedules?semester=3",
	} {
		resp, _ := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET %s seharusnya 400, dapat %d", path, resp.StatusCode)
		}
	}

	// 3. Akses kelas yang tidak diampu -> 403 FORBIDDEN_CLASS_ACCESS
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/teacher/classes/class-9z/students", nil))
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("guru akses kelas lain seharusnya 403, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 4. Izin class.all -> 200 meski bukan kelas yang diampu
	appAll := newApp("teacher-2", "class.all")
	resp, err = appAll.Test(httptest.NewRequest(http.MethodGet, "/api/v1/teacher/classes/class-9z/students", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("pengguna dengan izin class.all seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 5. Profil GTK tidak ditemukan -> 404
	resp, err = appAll.Test(httptest.NewRequest(http.MethodGet, "/api/v1/teacher/profile", nil))
	if err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("akun tanpa profil GTK seharusnya 404, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()
}
