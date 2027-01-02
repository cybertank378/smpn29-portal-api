package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

type stubTeacherDocsAttendanceRepo struct {
	updateErr   error
	deleteErr   error
	resetStatus string
}

func (s stubTeacherDocsAttendanceRepo) IsTeacherAssignedToClass(_ context.Context, teacherID, classID string) (bool, error) {
	return teacherID == "teacher-1" && classID == "class-8a", nil
}

func (s stubTeacherDocsAttendanceRepo) ListTeacherTeachingDocuments(_ context.Context, teacherID, status, _ string, _ int) ([]acadpg.TeacherTeachingDoc, error) {
	return []acadpg.TeacherTeachingDoc{{ID: "doc-1", TeacherID: teacherID, Title: "Modul Ajar", Status: status}}, nil
}

func (s stubTeacherDocsAttendanceRepo) UpdateTeacherTeachingDocument(_ context.Context, _, _, _, _, _ string) (string, error) {
	if s.updateErr != nil {
		return "", s.updateErr
	}
	if s.resetStatus != "" {
		return s.resetStatus, nil
	}
	return "SUBMITTED", nil
}

func (s stubTeacherDocsAttendanceRepo) DeleteTeacherTeachingDocument(_ context.Context, _, _ string) error {
	return s.deleteErr
}

func (s stubTeacherDocsAttendanceRepo) ListClassAttendances(_ context.Context, _, date string) ([]acadpg.ClassAttendanceEntry, error) {
	return []acadpg.ClassAttendanceEntry{{StudentProfileID: "sp-1", NIS: "1001", FullName: "Budi", Date: date, Status: "PRESENT"}}, nil
}

func (s stubTeacherDocsAttendanceRepo) UpsertClassAttendancesBatch(_ context.Context, _, _, _ string, items []acadpg.BatchAttendanceItem) (int, error) {
	return len(items), nil
}

func TestTeacherDocsAndBatchAttendance(t *testing.T) {
	newApp := func(repo stubTeacherDocsAttendanceRepo, perms ...string) *fiber.App {
		app := fiber.New()
		RegisterTeacherDocsAttendanceRoutes(app, func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{
				ID:          "teacher-1",
				Roles:       []string{"TEACHER"},
				Permissions: perms,
			})
			return c.Next()
		}, repo)
		return app
	}

	// 1. List teaching documents -> 200
	app := newApp(stubTeacherDocsAttendanceRepo{resetStatus: "SUBMITTED"}, "attendance.write")
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/teacher/teaching-documents?status=REJECTED&semester=1", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("list docs seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 2. Revisi dokumen REJECTED -> 200 & status reset ke SUBMITTED
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/teacher/teaching-documents/doc-1", bytes.NewReader([]byte(`{"title":"Modul Ajar Revisi"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("revisi dokumen seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	var patchBody struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&patchBody)
	_ = resp.Body.Close()
	if patchBody.Data.Status != "SUBMITTED" {
		t.Fatalf("status revisi seharusnya SUBMITTED, dapat %s", patchBody.Data.Status)
	}

	// 3. Edit & Delete dokumen yang sudah APPROVED -> 400
	appApproved := newApp(stubTeacherDocsAttendanceRepo{
		updateErr: acadpg.ErrTeachingDocApproved,
		deleteErr: acadpg.ErrTeachingDocApproved,
	})
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/teacher/teaching-documents/doc-ok", bytes.NewReader([]byte(`{"title":"Ubah"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = appApproved.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("edit dokumen APPROVED seharusnya 400, dapat %d", resp.StatusCode)
	}
	resp, _ = appApproved.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/teacher/teaching-documents/doc-ok", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("hapus dokumen APPROVED seharusnya 400, dapat %d", resp.StatusCode)
	}

	// 4. GET presensi kelas: assigned 200, unassigned 403, missing param 400
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/teacher/attendances?classId=class-8a&date=2027-01-02", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET presensi kelas diampu seharusnya 200, dapat %d", resp.StatusCode)
	}
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/teacher/attendances?classId=class-9z&date=2027-01-02", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET presensi kelas lain seharusnya 403, dapat %d", resp.StatusCode)
	}
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/teacher/attendances?classId=class-8a", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET presensi tanpa date seharusnya 400, dapat %d", resp.StatusCode)
	}

	// 5. POST presensi batch: valid 200, unassigned 403, > 60 items 400
	batchOK := []byte(`{"classId":"class-8a","date":"2027-01-02","items":[{"studentProfileId":"sp-1","status":"PRESENT"},{"studentProfileId":"sp-2","status":"LATE"}]}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/teacher/attendances/batch", bytes.NewReader(batchOK))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST presensi batch valid seharusnya 200, dapat %d", resp.StatusCode)
	}

	batchUnassigned := []byte(`{"classId":"class-9z","date":"2027-01-02","items":[{"studentProfileId":"sp-1","status":"PRESENT"}]}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/teacher/attendances/batch", bytes.NewReader(batchUnassigned))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST presensi batch kelas lain seharusnya 403, dapat %d", resp.StatusCode)
	}

	tooMany := make([]acadpg.BatchAttendanceItem, 61)
	for i := range tooMany {
		tooMany[i] = acadpg.BatchAttendanceItem{StudentProfileID: "sp-1", Status: "PRESENT"}
	}
	rawTooMany, _ := json.Marshal(map[string]any{"classId": "class-8a", "date": "2027-01-02", "items": tooMany})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/teacher/attendances/batch", bytes.NewReader(rawTooMany))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST presensi batch >60 item seharusnya 400, dapat %d", resp.StatusCode)
	}
}
