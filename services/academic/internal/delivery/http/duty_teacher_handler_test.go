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

type stubDutyTeacherRepo struct {
	dupSchedule bool
	notFound    bool
}

func (s stubDutyTeacherRepo) IsTeacherOnDutyToday(_ context.Context, teacherID string, _ int) (bool, error) {
	return teacherID == "teacher-on-duty", nil
}
func (s stubDutyTeacherRepo) ListDutySchedules(_ context.Context, _ string, _, _ int) ([]acadpg.DutyTeacherSchedule, error) {
	return []acadpg.DutyTeacherSchedule{{ID: "ds-1", TeacherID: "teacher-on-duty", DayOfWeek: 1}}, nil
}
func (s stubDutyTeacherRepo) CreateDutySchedule(_ context.Context, in acadpg.DutyTeacherSchedule) (acadpg.DutyTeacherSchedule, error) {
	if s.dupSchedule {
		return acadpg.DutyTeacherSchedule{}, acadpg.ErrDutyScheduleDuplicate
	}
	in.ID = "ds-new"
	return in, nil
}
func (s stubDutyTeacherRepo) DeleteDutySchedule(_ context.Context, _ string) error {
	if s.notFound {
		return acadpg.ErrDutyRecordNotFound
	}
	return nil
}
func (s stubDutyTeacherRepo) GetDutyTeacherToday(_ context.Context, date string, dayOfWeek int) (acadpg.DutyTeacherTodaySummary, error) {
	return acadpg.DutyTeacherTodaySummary{
		Date:            date,
		DayOfWeek:       dayOfWeek,
		DutyTeachers:    []acadpg.DutyTeacherSchedule{},
		TeacherAbsences: []acadpg.TeacherAbsence{},
		GatePasses:      []acadpg.StudentGatePass{},
		Logs:            []acadpg.DutyLog{},
	}, nil
}
func (s stubDutyTeacherRepo) ListTeacherAbsences(_ context.Context, _ string) ([]acadpg.TeacherAbsence, error) {
	return []acadpg.TeacherAbsence{}, nil
}
func (s stubDutyTeacherRepo) CreateTeacherAbsence(_ context.Context, _ string, in acadpg.TeacherAbsence) (acadpg.TeacherAbsence, error) {
	in.ID = "ta-new"
	return in, nil
}
func (s stubDutyTeacherRepo) UpdateTeacherAbsence(_ context.Context, _, _, _ string, _ *string) error {
	return nil
}
func (s stubDutyTeacherRepo) ListStudentGatePasses(_ context.Context, _, _ string) ([]acadpg.StudentGatePass, error) {
	return []acadpg.StudentGatePass{}, nil
}
func (s stubDutyTeacherRepo) CreateStudentGatePass(_ context.Context, _ string, in acadpg.StudentGatePass) (acadpg.StudentGatePass, error) {
	in.ID = "gp-new"
	return in, nil
}
func (s stubDutyTeacherRepo) ListDutyLogs(_ context.Context, _, _ string) ([]acadpg.DutyLog, error) {
	return []acadpg.DutyLog{}, nil
}
func (s stubDutyTeacherRepo) CreateDutyLog(_ context.Context, _ string, in acadpg.DutyLog) (acadpg.DutyLog, error) {
	in.ID = "dl-new"
	return in, nil
}
func (s stubDutyTeacherRepo) DeleteDutyLog(_ context.Context, _ string) error {
	return nil
}

func TestDutyTeacher_DynamicAuthAndOperations(t *testing.T) {
	newApp := func(repo stubDutyTeacherRepo, userID string, roles, perms []string) *fiber.App {
		app := fiber.New()
		RegisterDutyTeacherRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: userID, Roles: roles, Permissions: perms})
			return c.Next()
		}, repo)
		return app
	}

	// 1. Guru yang terjadwal piket hari ini -> 200 / 201
	appOnDuty := newApp(stubDutyTeacherRepo{}, "teacher-on-duty", []string{"TEACHER"}, nil)
	resp, err := appOnDuty.Test(httptest.NewRequest(http.MethodGet, "/api/v1/duty-teacher/today", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("guru piket GET /today seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	absBody := []byte(`{"teacherId":"t-2","reason":"SICK","taskNotes":"Latihan Hal 12"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/duty-teacher/teacher-absences", bytes.NewReader(absBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = appOnDuty.Test(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("guru piket POST /teacher-absences seharusnya 201, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	gpBody := []byte(`{"studentProfileId":"sp-1","passType":"LATE_ENTRY","passTime":"07:25","reason":"Ban bocor"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/duty-teacher/gate-passes", bytes.NewReader(gpBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = appOnDuty.Test(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("guru piket POST /gate-passes seharusnya 201, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	logBody := []byte(`{"category":"VISITOR","visitorName":"Dinas Pendidikan","description":"Monitoring pagi"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/duty-teacher/logs", bytes.NewReader(logBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = appOnDuty.Test(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("guru piket POST /logs seharusnya 201, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 2. Guru yang TIDAK terjadwal piket hari ini -> 403 FORBIDDEN_NOT_ON_DUTY
	appOffDuty := newApp(stubDutyTeacherRepo{}, "teacher-off-duty", []string{"TEACHER"}, nil)
	resp, err = appOffDuty.Test(httptest.NewRequest(http.MethodGet, "/api/v1/duty-teacher/today", nil))
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("guru tidak piket seharusnya 403, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 3. Pemilik izin curriculum.manage -> bypass 200
	appCurr := newApp(stubDutyTeacherRepo{}, "wakakur-1", []string{"VICE_PRINCIPAL_CURRICULUM"}, []string{"curriculum.manage", "schedules.manage"})
	resp, err = appCurr.Test(httptest.NewRequest(http.MethodGet, "/api/v1/duty-teacher/today", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("curriculum.manage seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 4. Penjadwalan oleh Wakasek Kurikulum: 201, duplicate 409, non-curriculum 403
	dsBody := []byte(`{"academicYear":"2026/2027","semester":1,"dayOfWeek":1,"teacherId":"t-1","isCoordinator":true}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/duty-schedules", bytes.NewReader(dsBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = appCurr.Test(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /curriculum/duty-schedules seharusnya 201, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	appDup := newApp(stubDutyTeacherRepo{dupSchedule: true}, "wakakur-1", []string{"VICE_PRINCIPAL_CURRICULUM"}, []string{"schedules.manage"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/duty-schedules", bytes.NewReader(dsBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = appDup.Test(req)
	if err != nil || resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplikat jadwal piket seharusnya 409, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	req = httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/duty-schedules", bytes.NewReader(dsBody))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appOnDuty.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("guru biasa tidak boleh menetapkan jadwal piket (403), dapat %d", resp.StatusCode)
	}
}
