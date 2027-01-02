package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
)

type stubRoomsRepo struct {
	createErr error
	deleteErr error
}

func (s *stubRoomsRepo) ListRooms(_ context.Context, _ string, _ bool) ([]opspg.RoomRecord, error) {
	return []opspg.RoomRecord{{ID: "rm-1", Code: "LAB-IPA-1", Name: "Lab IPA 1", RoomType: "LAB", IsActive: true}}, nil
}
func (s *stubRoomsRepo) CreateRoom(_ context.Context, _ string, input opspg.RoomRecord) (opspg.RoomRecord, error) {
	if s.createErr != nil {
		return opspg.RoomRecord{}, s.createErr
	}
	input.ID = "rm-new"
	return input, nil
}
func (s *stubRoomsRepo) UpdateRoom(_ context.Context, id, _ string, input opspg.RoomRecord) (opspg.RoomRecord, error) {
	input.ID = id
	return input, nil
}
func (s *stubRoomsRepo) DeleteRoom(_ context.Context, _ string) error {
	return s.deleteErr
}
func (s *stubRoomsRepo) ListTeachersLookup(_ context.Context, _ string) ([]opspg.LookupTeacher, error) {
	return []opspg.LookupTeacher{{ID: "st-1", UserID: "u-1", FullName: "Budi Santoso"}}, nil
}
func (s *stubRoomsRepo) ListStudentsLookup(_ context.Context, _, _ string) ([]opspg.LookupStudent, error) {
	return []opspg.LookupStudent{{ID: "sp-1", NIS: "26001", FullName: "Ani Wijaya"}}, nil
}

type stubMemCache struct {
	store map[string][]byte
}

func (c *stubMemCache) GetBytes(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := c.store[key]
	return v, ok, nil
}
func (c *stubMemCache) SetBytes(_ context.Context, key string, value []byte, _ time.Duration) error {
	c.store[key] = value
	return nil
}
func (c *stubMemCache) AllowRateLimit(_ context.Context, _ string, _ int64, _ time.Duration) (bool, error) {
	return true, nil
}
func (c *stubMemCache) DeleteKey(_ context.Context, key string) error {
	delete(c.store, key)
	return nil
}

func TestRoomsCRUDAndMasterLookup(t *testing.T) {
	authAs := func(perms ...string) fiber.Handler {
		return func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "u-1", Permissions: perms})
			return c.Next()
		}
	}

	repo := &stubRoomsRepo{}
	cache := &stubMemCache{store: make(map[string][]byte)}
	app := fiber.New()
	RegisterRoomsRoutes(app, authAs("facilities.manage"), repo, cache)
	RegisterMasterLookupRoutes(app, authAs("dashboard.view"), repo, cache)

	// Forbidden for non-facilities manager
	appDenied := fiber.New()
	RegisterRoomsRoutes(appDenied, authAs("dashboard.view"), repo, cache)
	reqDenied := httptest.NewRequest(http.MethodPost, "/api/v1/facilities/rooms", bytes.NewReader([]byte(`{"code":"R7A","name":"Kelas 7A","roomType":"CLASSROOM"}`)))
	reqDenied.Header.Set("Content-Type", "application/json")
	resp, _ := appDenied.Test(reqDenied)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}

	// Invalid roomType -> 400
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/facilities/rooms", bytes.NewReader([]byte(`{"code":"R7A","name":"Kelas 7A","roomType":"GARAGE"}`)))
	reqBad.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(reqBad)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}

	// Create valid -> 201
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/facilities/rooms", bytes.NewReader([]byte(`{"code":"R7A","name":"Kelas 7A","roomType":"CLASSROOM"}`)))
	reqOK.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(reqOK)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	// Duplicate code -> 409
	repo.createErr = opspg.ErrDuplicateCode
	reqDup := httptest.NewRequest(http.MethodPost, "/api/v1/facilities/rooms", bytes.NewReader([]byte(`{"code":"R7A","name":"Kelas 7A","roomType":"CLASSROOM"}`)))
	reqDup.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(reqDup)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 duplicate, got %d", resp.StatusCode)
	}

	// Delete in use -> 409 ROOM_IN_USE
	repo.deleteErr = opspg.ErrMasterInUse
	resp, _ = app.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/facilities/rooms/rm-1", nil))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 in-use, got %d", resp.StatusCode)
	}

	// Lookup rooms (miss then hit)
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/master/rooms", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 lookup rooms, got %d", resp.StatusCode)
	}
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/master/teachers", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 lookup teachers, got %d", resp.StatusCode)
	}
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/master/students", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 lookup students, got %d", resp.StatusCode)
	}
}
