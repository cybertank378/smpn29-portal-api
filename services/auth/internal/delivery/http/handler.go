package http

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/usecase"
)

// HandlerConfig menyimpan konfigurasi cookie dan redirect untuk auth-service.
type HandlerConfig struct {
	CookieDomain string
	CookieSecure bool
	JWTExpiry    time.Duration
	DashboardURL string
}

// Handler menangani seluruh endpoint HTTP microservice auth-service.
type Handler struct {
	service   *usecase.AuthService
	cfg       HandlerConfig
	jwtSecret string
}

// NewHandler membuat instance Handler baru.
func NewHandler(service *usecase.AuthService, jwtSecret string, cfg HandlerConfig) *Handler {
	if cfg.DashboardURL == "" {
		cfg.DashboardURL = "https://www.smpn29jkt.sch.id/dashboard"
	}
	if cfg.JWTExpiry <= 0 {
		cfg.JWTExpiry = time.Hour
	}
	return &Handler{
		service:   service,
		cfg:       cfg,
		jwtSecret: jwtSecret,
	}
}

// RegisterRoutes mendaftarkan route auth-service beserta healthcheck.
func (h *Handler) RegisterRoutes(app *fiber.App, revoker sharedmw.SessionRevoker, healthFn fiber.Handler) {
	app.Get("/health", healthFn)

	requireAuth := sharedmw.RequireAuth(h.jwtSecret, revoker, func(ctx context.Context, userID string) (sharedmw.Principal, error) {
		user, err := h.service.GetCurrentUser(ctx, userID)
		if err != nil {
			return sharedmw.Principal{}, err
		}
		return sharedmw.Principal{
			ID:           user.ID,
			Username:     user.Username,
			FullName:     user.FullName,
			Email:        user.Email,
			Roles:        user.Roles,
			Permissions:  user.Permissions,
			ScopeClassID: user.ScopeClassID,
		}, nil
	})

	group := app.Group("/api/v1/auth")
	group.Get("/login", h.Login)
	group.Get("/callback", h.Callback)
	group.Get("/me", requireAuth, h.Me)
	group.Post("/logout", h.Logout)
}

// Login mengarahkan pengguna ke IdP SSO sekolah dengan state CSRF di Redis.
func (h *Handler) Login(c *fiber.Ctx) error {
	redirectURL, err := h.service.StartLogin(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "OIDC_LOGIN_ERROR", "Gagal memulai proses login SSO.")
	}
	return c.Redirect(redirectURL, fiber.StatusFound)
}

// Callback menukar authorization code, upsert user, lalu mengembalikan accessToken Bearer JWT.
func (h *Handler) Callback(c *fiber.Ctx) error {
	state := c.Query("state")
	code := c.Query("code")
	if state == "" || code == "" {
		return writeError(c, fiber.StatusBadRequest, "INVALID_CALLBACK_PARAMS", "Parameter state dan code wajib disertakan.")
	}

	token, user, err := h.service.HandleCallback(c.UserContext(), state, code, c.IP(), c.Get("User-Agent"))
	if err != nil {
		if errors.Is(err, usecase.ErrInvalidState) {
			return writeError(c, fiber.StatusBadRequest, "INVALID_CSRF_STATE", "Validasi keamanan state login gagal. Silakan ulangi login.")
		}
		return writeError(c, fiber.StatusUnauthorized, "OIDC_CALLBACK_FAILED", "Gagal memverifikasi login SSO. Silakan coba kembali.")
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data": fiber.Map{
			"accessToken": token,
			"tokenType":   "Bearer",
			"expiresIn":   int(h.cfg.JWTExpiry.Seconds()),
			"user":        user,
		},
	})
}

// Me mengembalikan JSON AuthUser sesuai kontrak smpn29-portal-web.
func (h *Handler) Me(c *fiber.Ctx) error {
	p, ok := sharedmw.CurrentPrincipal(c)
	if !ok {
		return writeError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi login tidak ditemukan.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    p,
	})
}

// Logout mencabut sesi Bearer token di Redis.
func (h *Handler) Logout(c *fiber.Ctx) error {
	var tokenStr string
	authHeader := strings.TrimSpace(c.Get("Authorization"))
	if len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "bearer ") {
		tokenStr = strings.TrimSpace(authHeader[7:])
	}

	if err := h.service.Logout(c.UserContext(), tokenStr, c.IP(), c.Get("User-Agent")); err != nil {
		return writeError(c, fiber.StatusInternalServerError, "LOGOUT_ERROR", "Gagal mencabut sesi login.")
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data": fiber.Map{
			"message": "Berhasil keluar dari sesi.",
		},
	})
}

func writeError(c *fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(fiber.Map{
		"success": false,
		"error": fiber.Map{
			"code":    code,
			"message": message,
		},
	})
}
