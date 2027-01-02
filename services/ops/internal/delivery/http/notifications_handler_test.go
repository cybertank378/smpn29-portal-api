package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	opspg "github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

type stubNotifRepo struct {
	owner map[string]string
}

func (s *stubNotifRepo) ListNotifications(_ context.Context, userID string, _ bool, _ domain.Pagination) ([]opspg.NotificationRecord, int, int, error) {
	items := []opspg.NotificationRecord{{ID: "n-1", UserID: userID, Title: "Pengumuman", IsRead: false}}
	return items, 1, 1, nil
}
func (s *stubNotifRepo) MarkNotificationRead(_ context.Context, id, userID string) error {
	if s.owner[id] != userID {
		return errors.New("not found")
	}
	return nil
}
func (s *stubNotifRepo) MarkAllNotificationsRead(_ context.Context, _ string) (int64, error) {
	return 3, nil
}

func TestNotifications_OwnershipIsolation(t *testing.T) {
	repo := &stubNotifRepo{owner: map[string]string{"notif-b": "user-b", "notif-a": "user-a"}}

	app := fiber.New()
	RegisterNotificationsRoutes(app, func(c *fiber.Ctx) error {
		c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "user-a"})
		return c.Next()
	}, repo)

	// User A mencoba menandai baca notifikasi milik User B -> 404 (isolasi kepemilikan)
	resp, err := app.Test(httptest.NewRequest(http.MethodPatch, "/api/v1/notifications/notif-b/read", nil))
	if err != nil {
		t.Fatalf("request gagal: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("user A akses notifikasi user B seharusnya 404, dapat %d", resp.StatusCode)
	}

	// User A menandai baca notifikasi miliknya sendiri -> 200
	resp, _ = app.Test(httptest.NewRequest(http.MethodPatch, "/api/v1/notifications/notif-a/read", nil))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("user A akses notifikasi sendiri seharusnya 200, dapat %d", resp.StatusCode)
	}

	// GET /api/v1/notifications menyertakan unreadCount di meta
	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/notifications?unreadOnly=true", nil))
	if err != nil {
		t.Fatalf("GET notifications gagal: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var env struct {
		Meta struct {
			UnreadCount int `json:"unreadCount"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("decode gagal: %v", err)
	}
	if env.Meta.UnreadCount != 1 {
		t.Fatalf("diharapkan unreadCount=1, dapat %d", env.Meta.UnreadCount)
	}
}
