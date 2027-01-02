package http

import (
	"bytes"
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

type stubTeacherCharacterRepo struct {
	lastRecorder string
	lastReferrer string
}

func (s *stubTeacherCharacterRepo) ListTeacherDisciplinePoints(_ context.Context, recordedBy, studentProfileID, pointType string) ([]domain.DisciplinePoint, error) {
	s.lastRecorder = recordedBy
	return []domain.DisciplinePoint{{ID: "dp-1", StudentProfileID: studentProfileID, PointType: pointType, Points: 10}}, nil
}

func (s *stubTeacherCharacterRepo) CreateDisciplinePoint(_ context.Context, recordedBy string, input domain.DisciplinePoint) (domain.DisciplinePoint, error) {
	s.lastRecorder = recordedBy
	input.ID = "dp-new"
	return input, nil
}

func (s *stubTeacherCharacterRepo) ListTeacherCounselingReferrals(_ context.Context, referredBy string) ([]acadpg.CounselingReferral, error) {
	s.lastReferrer = referredBy
	return []acadpg.CounselingReferral{{ID: "ref-1", StudentProfileID: "sp-1", ReferredBy: referredBy, Reason: "Sering terlambat", Urgency: "MEDIUM", Status: "OPEN"}}, nil
}

func (s *stubTeacherCharacterRepo) CreateTeacherCounselingReferral(_ context.Context, referredBy, studentProfileID, reason, urgency string) (acadpg.CounselingReferral, error) {
	s.lastReferrer = referredBy
	return acadpg.CounselingReferral{ID: "ref-new", StudentProfileID: studentProfileID, ReferredBy: referredBy, Reason: reason, Urgency: urgency, Status: "OPEN"}, nil
}

func TestTeacherDisciplineAndCounselingReferrals(t *testing.T) {
	repo := &stubTeacherCharacterRepo{}
	app := fiber.New()
	RegisterTeacherCharacterRoutes(app, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "teacher-1", Roles: []string{"TEACHER"}})
		return c.Next()
	}, repo)

	// 1. GET & POST discipline-points
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/teacher/discipline-points?studentProfileId=sp-1&pointType=MERIT", nil))
	if err != nil || resp.StatusCode != http.StatusOK || repo.lastRecorder != "teacher-1" {
		t.Fatalf("GET discipline-points gagal: err=%v status=%d recorder=%s", err, resp.StatusCode, repo.lastRecorder)
	}
	_ = resp.Body.Close()

	dpValid := []byte(`{"studentProfileId":"sp-1","pointType":"VIOLATION","category":"DISIPLIN","points":5,"description":"Terlambat","occurredOn":"2027-01-02"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/teacher/discipline-points", bytes.NewReader(dpValid))
	req.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST discipline-points valid seharusnya 201, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	dpInvalid := []byte(`{"studentProfileId":"sp-1","pointType":"VIOLATION","category":"","points":0,"occurredOn":"2027-01-02"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/teacher/discipline-points", bytes.NewReader(dpInvalid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST discipline-points invalid seharusnya 400, dapat %d", resp.StatusCode)
	}

	// 2. GET & POST counseling-referrals + cek privasi BK
	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/teacher/counseling-referrals", nil))
	if err != nil || resp.StatusCode != http.StatusOK || repo.lastReferrer != "teacher-1" {
		t.Fatalf("GET counseling-referrals gagal: err=%v status=%d referrer=%s", err, resp.StatusCode, repo.lastReferrer)
	}
	rawBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	bodyStr := string(rawBody)
	for _, forbidden := range []string{"counselingLogs", "actionPlan", "counselorId", `"summary"`} {
		if strings.Contains(bodyStr, forbidden) {
			t.Fatalf("pelanggaran privasi BK: field %s bocor di response guru: %s", forbidden, bodyStr)
		}
	}

	refValid := []byte(`{"studentProfileId":"sp-1","reason":"Perlu pendampingan belajar"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/teacher/counseling-referrals", bytes.NewReader(refValid))
	req.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST counseling-referrals valid seharusnya 201, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	refInvalid := []byte(`{"studentProfileId":"","reason":""}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/teacher/counseling-referrals", bytes.NewReader(refInvalid))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST counseling-referrals kosong seharusnya 400, dapat %d", resp.StatusCode)
	}
}
