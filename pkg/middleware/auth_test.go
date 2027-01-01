package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

type stubRevoker struct {
	revoked bool
}

func (r stubRevoker) IsSessionRevoked(_ context.Context, _ string) (bool, error) {
	return r.revoked, nil
}

func makeJWT(t *testing.T, secret, uid, jti string, roles, perms []string, scope *string) string {
	t.Helper()
	claims := SessionClaims{
		UserID:       uid,
		Roles:        roles,
		Permissions:  perms,
		ScopeClassID: scope,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        jti,
			Subject:   uid,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("gagal membuat JWT: %v", err)
	}
	return tok
}

func TestSharedMiddlewareJWTRevocationAndScope(t *testing.T) {
	const secret = "shared-middleware-test-secret-32!"
	scope := "class-9a"

	app := fiber.New()
	app.Get("/admin", RequireAuth(secret, stubRevoker{revoked: false}, nil), RequirePermission("admin:manage"), func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})
	app.Get("/revoked", RequireAuth(secret, stubRevoker{revoked: true}, nil), func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})
	app.Get("/classes/:classId", RequireAuth(secret, stubRevoker{revoked: false}, nil), RequireScopeClass("classId"), func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	// 1. Admin wildcard via Bearer header -> 200
	adminTok := makeJWT(t, secret, "u-admin", "jti-1", []string{"ADMIN"}, []string{"*"}, nil)
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	resp, err := app.Test(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("admin seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}

	// 2. Cookie tanpa Bearer header -> 401
	req = httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: adminTok})
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("cookie tanpa Bearer header seharusnya 401, dapat err=%v status=%d", err, resp.StatusCode)
	}

	// 3. Revoked session -> 401
	req = httptest.NewRequest(http.MethodGet, "/revoked", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sesi revoked seharusnya 401, dapat err=%v status=%d", err, resp.StatusCode)
	}

	// 3. Wali kelas 9A akses 9A -> 200, akses 8B -> 403
	waliTok := makeJWT(t, secret, "u-wali", "jti-2", []string{"HOMEROOM_TEACHER"}, []string{"class.read"}, &scope)
	req = httptest.NewRequest(http.MethodGet, "/classes/class-9a", nil)
	req.Header.Set("Authorization", "Bearer "+waliTok)
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("wali 9A akses 9A seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}

	req = httptest.NewRequest(http.MethodGet, "/classes/class-8b", nil)
	req.Header.Set("Authorization", "Bearer "+waliTok)
	resp, err = app.Test(req)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wali 9A akses 8B seharusnya 403, dapat err=%v status=%d", err, resp.StatusCode)
	}
}
