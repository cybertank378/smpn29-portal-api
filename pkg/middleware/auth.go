package middleware

import (
	"context"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

const (
	// SessionCookieName adalah nama cookie sesi lintas subdomain.
	SessionCookieName = "smpn29_session"
	// PrincipalContextKey adalah kunci penyimpanan Principal di Fiber Locals.
	PrincipalContextKey = "auth_user"
)

// SessionClaims menyimpan klaim standar JWT yang dipakai lintas microservice.
type SessionClaims struct {
	UserID       string   `json:"uid"`
	Roles        []string `json:"roles"`
	Permissions  []string `json:"permissions,omitempty"`
	ScopeClassID *string  `json:"scopeClassId,omitempty"`
	jwt.RegisteredClaims
}

// Principal merepresentasikan identitas terverifikasi pada context request microservice.
type Principal struct {
	ID           string   `json:"id"`
	Username     string   `json:"username"`
	FullName     string   `json:"fullName"`
	Email        string   `json:"email"`
	Roles        []string `json:"roles"`
	Permissions  []string `json:"permissions"`
	ScopeClassID *string  `json:"scopeClassId,omitempty"`
	SessionID    string   `json:"-"`
}

// HasPermission memeriksa apakah principal memiliki izin tertentu atau wildcard "*".
// Mendukung normalisasi sementara ":" -> "." agar token lama tetap kompatibel saat transisi.
func (p Principal) HasPermission(perm string) bool {
	if slices.Contains(p.Permissions, "*") || slices.Contains(p.Permissions, perm) {
		return true
	}
	norm := strings.ReplaceAll(perm, ":", ".")
	for _, held := range p.Permissions {
		if strings.ReplaceAll(held, ":", ".") == norm {
			return true
		}
	}
	return false
}

// CanAccessClass memeriksa apakah principal berwenang mengakses kelas tertentu.
func (p Principal) CanAccessClass(classID string) bool {
	if classID == "" {
		return false
	}
	if p.HasPermission("*") || p.HasPermission("class.all") {
		return true
	}
	if p.ScopeClassID == nil || *p.ScopeClassID == "" {
		return false
	}
	return *p.ScopeClassID == classID
}

// SessionRevoker memeriksa apakah ID sesi (jti) sudah dicabut di Redis.
type SessionRevoker interface {
	IsSessionRevoked(ctx context.Context, jti string) (bool, error)
}

// PrincipalLoader memuat profil segar Principal dari database jika diperlukan.
type PrincipalLoader func(ctx context.Context, userID string) (Principal, error)

// CurrentPrincipal mengambil Principal dari Fiber Locals jika tersedia.
func CurrentPrincipal(c *fiber.Ctx) (Principal, bool) {
	val := c.Locals(PrincipalContextKey)
	p, ok := val.(Principal)
	return p, ok
}

// RequireAuth memvalidasi header Authorization: Bearer <JWT> dengan HS256,
// memeriksa status pencabutan sesi di Redis bila revoker disediakan, dan memuat profil user.
func RequireAuth(jwtSecret string, revoker SessionRevoker, loader PrincipalLoader) fiber.Handler {
	secretBytes := []byte(jwtSecret)
	return func(c *fiber.Ctx) error {
		tokenStr := extractToken(c)
		if tokenStr == "" {
			return writeError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi login tidak ditemukan. Silakan masuk terlebih dahulu.")
		}

		claims, err := ParseSessionToken(tokenStr, secretBytes)
		if err != nil {
			return writeError(c, fiber.StatusUnauthorized, "INVALID_TOKEN", "Sesi login tidak valid atau telah berakhir.")
		}

		if revoker != nil && claims.ID != "" {
			revoked, revErr := revoker.IsSessionRevoked(c.UserContext(), claims.ID)
			if revErr != nil {
				return writeError(c, fiber.StatusServiceUnavailable, "SESSION_CHECK_FAILED", "Gagal memverifikasi status sesi.")
			}
			if revoked {
				return writeError(c, fiber.StatusUnauthorized, "SESSION_REVOKED", "Sesi Anda telah berakhir. Silakan login kembali.")
			}
		}

		principal := Principal{
			ID:           claims.UserID,
			Roles:        claims.Roles,
			Permissions:  claims.Permissions,
			ScopeClassID: claims.ScopeClassID,
			SessionID:    claims.ID,
		}

		if loader != nil {
			loaded, loadErr := loader(c.UserContext(), claims.UserID)
			if loadErr != nil {
				return writeError(c, fiber.StatusUnauthorized, "USER_NOT_FOUND", "Akun pengguna tidak ditemukan atau sudah tidak aktif.")
			}
			loaded.SessionID = claims.ID
			principal = loaded
		}

		c.Locals(PrincipalContextKey, principal)
		return c.Next()
	}
}

// RequirePermission memastikan principal memiliki izin yang diperlukan.
func RequirePermission(perm string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		p, ok := CurrentPrincipal(c)
		if !ok {
			return writeError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan untuk mengakses sumber daya ini.")
		}
		if !p.HasPermission(perm) {
			return writeError(c, fiber.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki izin untuk mengakses fitur ini.")
		}
		return c.Next()
	}
}

// RequireScopeClass membatasi akses berdasarkan scope_class_id principal.
func RequireScopeClass(paramName string) fiber.Handler {
	if paramName == "" {
		paramName = "classId"
	}
	return func(c *fiber.Ctx) error {
		p, ok := CurrentPrincipal(c)
		if !ok {
			return writeError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan untuk mengakses sumber daya ini.")
		}
		classID := c.Params(paramName)
		if classID == "" {
			classID = c.Query(paramName)
		}
		if !p.CanAccessClass(classID) {
			return writeError(c, fiber.StatusForbidden, "FORBIDDEN_CLASS_SCOPE", "Anda tidak memiliki akses ke data kelas ini.")
		}
		return c.Next()
	}
}

// ParseSessionToken memverifikasi tanda tangan HS256 dan masa berlaku token JWT.
func ParseSessionToken(tokenStr string, secret []byte) (SessionClaims, error) {
	if tokenStr == "" || len(secret) == 0 {
		return SessionClaims{}, jwt.ErrTokenInvalidClaims
	}

	var claims SessionClaims
	parsed, err := jwt.ParseWithClaims(tokenStr, &claims, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return secret, nil
	})
	if err != nil || !parsed.Valid || claims.UserID == "" {
		return SessionClaims{}, jwt.ErrTokenInvalidClaims
	}
	return claims, nil
}

func extractToken(c *fiber.Ctx) string {
	authHeader := strings.TrimSpace(c.Get("Authorization"))
	if len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "bearer ") {
		return strings.TrimSpace(authHeader[7:])
	}
	return ""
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
