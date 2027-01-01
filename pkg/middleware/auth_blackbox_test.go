package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
)

type fakeRevoker struct {
	revoked bool
}

func (f fakeRevoker) IsSessionRevoked(_ context.Context, _ string) (bool, error) {
	return f.revoked, nil
}

// TestRequireAuth_Blackbox menguji kontrak keamanan middleware JWT lintas microservice (blackbox)
// dengan pola AAA (Arrange, Act, Assert) untuk kasus positif dan negatif.
func TestRequireAuth_Blackbox(t *testing.T) {
	const secret = "blackbox-jwt-secret-key-min-32!!"

	sign := func(claims middleware.SessionClaims) string {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
		if err != nil {
			t.Fatalf("gagal menandatangani token uji: %v", err)
		}
		return tok
	}

	app := fiber.New()
	app.Get("/me", middleware.RequireAuth(secret, fakeRevoker{revoked: false}, nil), func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	t.Run("Positive_ValidBearerToken", func(t *testing.T) {
		// Arrange
		tok := sign(middleware.SessionClaims{
			UserID:           "user-1",
			RegisteredClaims: jwt.RegisteredClaims{ID: "jti-ok", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		})
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer "+tok)

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("diharapkan 200 untuk Bearer token valid, dapat err=%v status=%d", err, resp.StatusCode)
		}
	})

	t.Run("Negative_CookieOnlyRejectedWith401", func(t *testing.T) {
		// Arrange
		tok := sign(middleware.SessionClaims{
			UserID:           "user-1",
			RegisteredClaims: jwt.RegisteredClaims{ID: "jti-cookie", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		})
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: tok})

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("diharapkan 401 jika hanya mengirim cookie tanpa Bearer, dapat err=%v status=%d", err, resp.StatusCode)
		}
	})

	t.Run("Negative_MissingTokenReturns401", func(t *testing.T) {
		// Arrange
		req := httptest.NewRequest(http.MethodGet, "/me", nil)

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("diharapkan 401 tanpa token, dapat err=%v status=%d", err, resp.StatusCode)
		}
	})

	t.Run("Negative_ExpiredTokenReturns401", func(t *testing.T) {
		// Arrange
		tok := sign(middleware.SessionClaims{
			UserID:           "user-1",
			RegisteredClaims: jwt.RegisteredClaims{ID: "jti-exp", ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute))},
		})
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer "+tok)

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("diharapkan 401 untuk token kedaluwarsa, dapat err=%v status=%d", err, resp.StatusCode)
		}
	})

	t.Run("Negative_AlgNoneTokenRejectedWith401", func(t *testing.T) {
		// Arrange
		unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, middleware.SessionClaims{
			UserID:           "user-1",
			RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		}).SignedString(jwt.UnsafeAllowNoneSignatureType)
		if err != nil {
			t.Fatalf("gagal membuat token none: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer "+unsigned)

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("diharapkan 401 untuk token alg:none, dapat err=%v status=%d", err, resp.StatusCode)
		}
	})
}
