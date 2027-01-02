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

type stubIncomingLettersRepo struct {
	forbiddenDisp bool
}

func (stubIncomingLettersRepo) ListIncomingLetters(_ context.Context, _, _, _ string, _ domain.Pagination) ([]opspg.IncomingLetter, int, error) {
	return []opspg.IncomingLetter{{ID: "il-1", AgendaNumber: "AG-001", Status: "RECEIVED"}}, 1, nil
}
func (stubIncomingLettersRepo) CreateIncomingLetter(_ context.Context, _ string, in opspg.IncomingLetter) (opspg.IncomingLetter, error) {
	in.ID = "il-new"
	in.Status = "RECEIVED"
	return in, nil
}
func (stubIncomingLettersRepo) UpdateIncomingLetter(_ context.Context, _ string, _ opspg.IncomingLetter) error {
	return nil
}
func (stubIncomingLettersRepo) DeleteIncomingLetter(_ context.Context, _ string) error {
	return nil
}
func (stubIncomingLettersRepo) ListLetterDispositions(_ context.Context, letterID string) ([]opspg.LetterDisposition, error) {
	return []opspg.LetterDisposition{{ID: "d-1", IncomingLetterID: letterID, Status: "PENDING"}}, nil
}
func (stubIncomingLettersRepo) CreateLetterDisposition(_ context.Context, from, letterID string, in opspg.LetterDisposition) (opspg.LetterDisposition, error) {
	in.ID = "d-new"
	in.FromUserID = from
	in.IncomingLetterID = letterID
	in.Status = "PENDING"
	return in, nil
}
func (s stubIncomingLettersRepo) UpdateDispositionStatus(_ context.Context, _, _ string, _ bool, _ string) error {
	if s.forbiddenDisp {
		return opspg.ErrDispositionForbidden
	}
	return nil
}

func TestIncomingLetters_AndDispositions(t *testing.T) {
	newApp := func(repo stubIncomingLettersRepo, userID string, perms ...string) *fiber.App {
		app := fiber.New()
		RegisterIncomingLettersRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: userID, Permissions: perms})
			return c.Next()
		}, repo)
		return app
	}

	// 1. TU CRUD surat masuk + disposisi
	appTU := newApp(stubIncomingLettersRepo{}, "tu-1", "letters.manage")
	resp, _ := appTU.Test(httptest.NewRequest(http.MethodGet, "/api/v1/administration/incoming-letters?status=RECEIVED", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET incoming-letters seharusnya 200, dapat %d", resp.StatusCode)
	}

	createBody := []byte(`{"agendaNumber":"AG-002","letterNumber":"421/01/DISDIK","sender":"Disdik DKI","subject":"Undangan Rapat","urgency":"URGENT"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/administration/incoming-letters", bytes.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appTU.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST incoming-letters seharusnya 201, dapat %d", resp.StatusCode)
	}

	// 2. Kepala Sekolah (approvals.manage) dapat membuat disposisi -> 201
	appPrincipal := newApp(stubIncomingLettersRepo{}, "kepsek-1", "approvals.manage")
	dispBody := []byte(`{"toUserId":"wakakur-1","instruction":"Mohon hadiri dan laporkan"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/administration/incoming-letters/il-1/dispositions", bytes.NewReader(dispBody))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appPrincipal.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST disposisi oleh approvals.manage seharusnya 201, dapat %d", resp.StatusCode)
	}

	// 3. Penerima disposisi update status -> 200, bukan penerima -> 403
	appRecipient := newApp(stubIncomingLettersRepo{}, "wakakur-1")
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/administration/dispositions/d-1/status", bytes.NewReader([]byte(`{"status":"COMPLETED"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appRecipient.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("penerima disposisi seharusnya 200, dapat %d", resp.StatusCode)
	}

	appOther := newApp(stubIncomingLettersRepo{forbiddenDisp: true}, "other-user")
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/administration/dispositions/d-1/status", bytes.NewReader([]byte(`{"status":"COMPLETED"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appOther.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bukan penerima disposisi seharusnya 403, dapat %d", resp.StatusCode)
	}
}
