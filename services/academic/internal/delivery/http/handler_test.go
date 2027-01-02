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
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/domain"
)

type stubAcademicRepo struct {
	conflict bool
	logs     []domain.CounselingLog
}

func (s *stubAcademicRepo) GetExecutiveKPI(_ context.Context) (domain.ExecutiveKPI, error) {
	return domain.ExecutiveKPI{ActiveStudents: 800}, nil
}
func (s *stubAcademicRepo) ListApprovals(_ context.Context, _ string) ([]domain.ApprovalItem, error) {
	return []domain.ApprovalItem{}, nil
}
func (s *stubAcademicRepo) DecideApproval(_ context.Context, _, _, _, _ string) error { return nil }
func (s *stubAcademicRepo) ListEWSAlerts(_ context.Context) ([]domain.EWSAlert, error) {
	return []domain.EWSAlert{}, nil
}
func (s *stubAcademicRepo) ListSchedules(_ context.Context, _, _ string) ([]domain.ScheduleItem, error) {
	return []domain.ScheduleItem{}, nil
}
func (s *stubAcademicRepo) HasScheduleConflict(_ context.Context, _ domain.ScheduleItem) (bool, error) {
	return s.conflict, nil
}
func (s *stubAcademicRepo) CreateSchedule(_ context.Context, item domain.ScheduleItem) (domain.ScheduleItem, error) {
	item.ID = "sched-1"
	return item, nil
}
func (s *stubAcademicRepo) ListTeachingDocuments(_ context.Context, _ string) ([]domain.TeachingDocumentSummary, error) {
	return []domain.TeachingDocumentSummary{}, nil
}
func (s *stubAcademicRepo) GetReportCardProgress(_ context.Context, _ string, _ int) ([]domain.ReportCardProgress, error) {
	return []domain.ReportCardProgress{}, nil
}
func (s *stubAcademicRepo) UpsertAttendance(_ context.Context, _ domain.AttendanceInput, _ string) error {
	return nil
}
func (s *stubAcademicRepo) ListLeaveRequests(_ context.Context, _ string) ([]domain.LeaveRequest, error) {
	return []domain.LeaveRequest{}, nil
}
func (s *stubAcademicRepo) ListDisciplinePoints(_ context.Context, _ string) ([]domain.DisciplinePoint, error) {
	return []domain.DisciplinePoint{}, nil
}
func (s *stubAcademicRepo) ListExtracurriculars(_ context.Context) ([]domain.ExtracurricularItem, error) {
	return []domain.ExtracurricularItem{}, nil
}
func (s *stubAcademicRepo) ListCounselingLogs(_ context.Context, _ string) ([]domain.CounselingLog, error) {
	return s.logs, nil
}
func (s *stubAcademicRepo) CreateCounselingLog(_ context.Context, counselorID string, input domain.CounselingLogInput) (domain.CounselingLog, error) {
	return domain.CounselingLog{ID: "bk-1", CounselorID: counselorID, StudentProfileID: input.StudentProfileID}, nil
}
func (s *stubAcademicRepo) ListAtRiskStudents(_ context.Context) ([]domain.EWSAlert, error) {
	return []domain.EWSAlert{}, nil
}
func (s *stubAcademicRepo) VerifyTeachingDocument(_ context.Context, _, _, _ string) error { return nil }
func (s *stubAcademicRepo) GetAttendanceSummary(_ context.Context, date string) (domain.AttendanceSummary, error) {
	return domain.AttendanceSummary{Date: date}, nil
}
func (s *stubAcademicRepo) CreateDisciplinePoint(_ context.Context, _ string, input domain.DisciplinePoint) (domain.DisciplinePoint, error) {
	return input, nil
}
func (s *stubAcademicRepo) CreateExtracurricular(_ context.Context, item domain.ExtracurricularItem) (domain.ExtracurricularItem, error) {
	return item, nil
}
func (s *stubAcademicRepo) AddExtracurricularMember(_ context.Context, _, _, _, _ string) error {
	return nil
}
func (s *stubAcademicRepo) ListTeacherSchedulesToday(_ context.Context, _ string, _ int) ([]domain.ScheduleItem, error) {
	return []domain.ScheduleItem{}, nil
}
func (s *stubAcademicRepo) ListJournals(_ context.Context, _ string) ([]domain.LessonJournal, error) {
	return []domain.LessonJournal{}, nil
}
func (s *stubAcademicRepo) CreateJournal(_ context.Context, _ string, journal domain.LessonJournal) (domain.LessonJournal, error) {
	return journal, nil
}
func (s *stubAcademicRepo) ListHomeroomStudents(_ context.Context, _ string) ([]domain.HomeroomStudent, error) {
	return []domain.HomeroomStudent{{ID: "s-1", FullName: "Siswa 9A"}}, nil
}
func (s *stubAcademicRepo) ListHomeroomLeaveRequests(_ context.Context, _, _ string) ([]domain.LeaveRequest, error) {
	return []domain.LeaveRequest{}, nil
}
func (s *stubAcademicRepo) ReviewLeaveRequest(_ context.Context, _, _, _, _ string) error { return nil }
func (s *stubAcademicRepo) GetStudentOverviewByUserID(_ context.Context, _ string, _ int) (domain.StudentOverview, error) {
	return domain.StudentOverview{}, nil
}
func (s *stubAcademicRepo) ListStudentReportCards(_ context.Context, _ string) ([]domain.ReportCardItem, error) {
	return []domain.ReportCardItem{}, nil
}
func (s *stubAcademicRepo) ListParentChildren(_ context.Context, _ string) ([]domain.ChildSummary, error) {
	return []domain.ChildSummary{}, nil
}
func (s *stubAcademicRepo) IsParentOfStudent(_ context.Context, _, studentProfileID string) (bool, error) {
	return studentProfileID == "child-owned", nil
}
func (s *stubAcademicRepo) GetChildOverview(_ context.Context, studentProfileID string, _ int) (domain.StudentOverview, error) {
	return domain.StudentOverview{StudentProfileID: studentProfileID}, nil
}
func (s *stubAcademicRepo) CreateLeaveRequest(_ context.Context, _ string, input domain.CreateLeaveRequestInput) (domain.LeaveRequest, error) {
	return domain.LeaveRequest{ID: "lr-1", StudentProfileID: input.StudentProfileID}, nil
}

func TestHomeroomScopeAndParentOwnership(t *testing.T) {
	scope := "class-9a"
	repo := &stubAcademicRepo{}

	appWali := fiber.New()
	NewHandler(repo, nil).RegisterRoutes(appWali, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:           "wali-1",
			Roles:        []string{"HOMEROOM_TEACHER"},
			Permissions:  []string{"class.read"},
			ScopeClassID: &scope,
		})
		return c.Next()
	}, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	resp, _ := appWali.Test(httptest.NewRequest(http.MethodGet, "/api/v1/homeroom/students?classId=class-8b", nil))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wali 9A akses 8B seharusnya 403, dapat %d", resp.StatusCode)
	}
	resp, _ = appWali.Test(httptest.NewRequest(http.MethodGet, "/api/v1/homeroom/students?classId=class-9a", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("wali 9A akses 9A seharusnya 200, dapat %d", resp.StatusCode)
	}

	appParent := fiber.New()
	NewHandler(repo, nil).RegisterRoutes(appParent, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:          "parent-1",
			Roles:       []string{"PARENT"},
			Permissions: []string{"children.read"},
		})
		return c.Next()
	}, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	resp, _ = appParent.Test(httptest.NewRequest(http.MethodGet, "/api/v1/parent/children/child-other/overview", nil))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("ortu akses anak orang lain seharusnya 403, dapat %d", resp.StatusCode)
	}
	resp, _ = appParent.Test(httptest.NewRequest(http.MethodGet, "/api/v1/parent/children/child-owned/overview", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ortu akses anak sendiri seharusnya 200, dapat %d", resp.StatusCode)
	}
}

func TestCounselingStrictRBACIsolation(t *testing.T) {
	repo := &stubAcademicRepo{logs: []domain.CounselingLog{{ID: "bk-1"}}}

	// 1. Admin wildcard TANPA role COUNSELOR/izin khusus -> harus 403
	appAdmin := fiber.New()
	NewHandler(repo, nil).RegisterRoutes(appAdmin, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:          "admin-1",
			Roles:       []string{"ADMIN"},
			Permissions: []string{"*"},
		})
		return c.Next()
	}, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	resp, err := appAdmin.Test(httptest.NewRequest(http.MethodGet, "/api/v1/counseling/logs", nil))
	if err != nil {
		t.Fatalf("request gagal: %v", err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("diharapkan 403 untuk ADMIN tanpa izin BK khusus, dapat %d", resp.StatusCode)
	}

	// 2. Guru BK -> harus 200
	appCounselor := fiber.New()
	NewHandler(repo, nil).RegisterRoutes(appCounselor, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:          "bk-user-1",
			Roles:       []string{"COUNSELOR"},
			Permissions: []string{"counseling.read", "counseling.write"},
		})
		return c.Next()
	}, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	resp, err = appCounselor.Test(httptest.NewRequest(http.MethodGet, "/api/v1/counseling/logs", nil))
	if err != nil {
		t.Fatalf("request gagal: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("diharapkan 200 untuk COUNSELOR, dapat %d", resp.StatusCode)
	}
}

func TestScheduleAntiConflict(t *testing.T) {
	repo := &stubAcademicRepo{conflict: true}
	app := fiber.New()
	NewHandler(repo, nil).RegisterRoutes(app, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
			ID:          "wakakur-1",
			Roles:       []string{"VICE_PRINCIPAL_CURRICULUM"},
			Permissions: []string{"schedules.manage"},
		})
		return c.Next()
	}, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	body := []byte(`{"academicYear":"2026/2027","semester":1,"classId":"c1","subjectId":"s1","teacherId":"t1","dayOfWeek":1,"startTime":"07:00","endTime":"08:30"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/curriculum/schedules", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request gagal: %v", err)
	}
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("diharapkan 409 Conflict saat jadwal bentrok, dapat %d", resp.StatusCode)
	}
}

type stubPortalExtRepo struct{}

func (s *stubPortalExtRepo) IsParentOfStudent(_ context.Context, _, studentProfileID string) (bool, error) {
	return studentProfileID == "child-owned", nil
}
func (s *stubPortalExtRepo) GetChildProfile(_ context.Context, studentProfileID string) (domain.ChildProfile, error) {
	name := "Wali 9A"
	return domain.ChildProfile{StudentProfileID: studentProfileID, NIS: "12345", FullName: "Budi", HomeroomTeacherName: &name}, nil
}
func (s *stubPortalExtRepo) ListParentLeaveRequests(_ context.Context, _, _, _ string) ([]domain.LeaveRequest, error) {
	return []domain.LeaveRequest{{ID: "lr-1", Status: "PENDING"}}, nil
}
func (s *stubPortalExtRepo) ListChildReportCards(_ context.Context, _ string) ([]domain.ReportCardItem, error) {
	return []domain.ReportCardItem{{ID: "rc-1", IsPublished: true}}, nil
}
func (s *stubPortalExtRepo) FindStudentProfileIDByUserID(_ context.Context, _ string) (string, error) {
	return "sp-self", nil
}
func (s *stubPortalExtRepo) ListStudentAttendances(_ context.Context, _ string, _, _ int) ([]acadpg.AttendanceEntry, error) {
	return []acadpg.AttendanceEntry{{Date: "2027-01-01", Status: "PRESENT"}}, nil
}
func (s *stubPortalExtRepo) ListStudentExamGrades(_ context.Context, _, _ string, _ int, _ string) ([]acadpg.ExamGradeRow, error) {
	return []acadpg.ExamGradeRow{{ExamType: "PTS", Score: 88.5}}, nil
}
func (s *stubPortalExtRepo) GetHomeroomAttendanceSummary(_ context.Context, _, date string, _, _ int) (domain.AttendanceSummary, error) {
	return domain.AttendanceSummary{Date: date, Present: 30}, nil
}
func (s *stubPortalExtRepo) ListHomeroomDisciplinePoints(_ context.Context, _ string) ([]domain.DisciplinePoint, error) {
	return []domain.DisciplinePoint{{ID: "dp-1", Points: 10}}, nil
}
func (s *stubPortalExtRepo) UpdateHomeroomReportCardNotes(_ context.Context, _, _, _ string) error {
	return nil
}

func TestPortalExtended_ParentStudentHomeroom(t *testing.T) {
	repo := &stubPortalExtRepo{}

	t.Run("Parent_OwnershipEnforcedAndHistoryAccessible", func(t *testing.T) {
		app := fiber.New()
		RegisterPortalExtendedRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "parent-1", Roles: []string{"PARENT"}})
			return c.Next()
		}, repo)

		for _, path := range []string{
			"/api/v1/parent/children/child-other/profile",
			"/api/v1/parent/children/child-other/report-cards",
			"/api/v1/parent/children/child-other/attendances?month=1&year=2027",
			"/api/v1/parent/children/child-other/grades?examType=PTS",
		} {
			resp, _ := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("akses anak orang lain %s seharusnya 403, dapat %d", path, resp.StatusCode)
			}
		}

		for _, path := range []string{
			"/api/v1/parent/leave-requests?studentId=child-owned&status=PENDING",
			"/api/v1/parent/children/child-owned/profile",
			"/api/v1/parent/children/child-owned/report-cards",
			"/api/v1/parent/children/child-owned/attendances",
			"/api/v1/parent/children/child-owned/grades?academicYear=2026/2027&semester=1&examType=PTS",
		} {
			resp, _ := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("akses parent sah %s seharusnya 200, dapat %d", path, resp.StatusCode)
			}
		}
	})

	t.Run("Student_SelfAttendancesAndGrades", func(t *testing.T) {
		app := fiber.New()
		RegisterPortalExtendedRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "student-1", Roles: []string{"STUDENT"}})
			return c.Next()
		}, repo)

		for _, path := range []string{
			"/api/v1/student/attendances?month=1&year=2027",
			"/api/v1/student/grades?academicYear=2026/2027&semester=1&examType=PTS",
		} {
			resp, _ := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("akses student %s seharusnya 200, dapat %d", path, resp.StatusCode)
			}
		}
	})

	t.Run("Homeroom_ScopeEnforcedForSummaryDisciplineAndNotes", func(t *testing.T) {
		scope := "class-9a"
		app := fiber.New()
		RegisterPortalExtendedRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "wali-1", Roles: []string{"HOMEROOM_TEACHER"}, ScopeClassID: &scope})
			return c.Next()
		}, repo)

		resp, _ := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/homeroom/attendances/summary?classId=class-8b&date=2027-01-01", nil))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("summary kelas lain seharusnya 403, dapat %d", resp.StatusCode)
		}

		resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/homeroom/discipline-points?classId=class-8b", nil))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("discipline-points kelas lain seharusnya 403, dapat %d", resp.StatusCode)
		}

		req := httptest.NewRequest(http.MethodPatch, "/api/v1/homeroom/report-cards/rc-1/notes?classId=class-9a", bytes.NewReader([]byte(`{"notes":"Pertahankan prestasi!"}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, _ = app.Test(req)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("update catatan e-Rapor rombel sendiri seharusnya 200, dapat %d", resp.StatusCode)
		}
	})
}
