package usecase

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

const stateByteLength = 32

// ErrInvalidState menandakan token state CSRF tidak valid atau sudah digunakan.
var ErrInvalidState = errors.New("state CSRF tidak valid atau kedaluwarsa")

// AuthService mengorkestrasi OIDC SSO, penerbitan JWT ber-jti, revokasi sesi, dan audit log.
type AuthService struct {
	repo      domain.AuthRepository
	sessions  domain.SessionStore
	oidc      domain.OIDCProvider
	jwtSecret []byte
	jwtExpiry time.Duration
	log       *slog.Logger
}

// NewAuthService membuat instance AuthService baru.
func NewAuthService(
	repo domain.AuthRepository,
	sessions domain.SessionStore,
	oidc domain.OIDCProvider,
	jwtSecret string,
	jwtExpiry time.Duration,
	log *slog.Logger,
) *AuthService {
	if jwtExpiry <= 0 {
		jwtExpiry = time.Hour
	}
	if log == nil {
		log = slog.Default()
	}
	return &AuthService{
		repo:      repo,
		sessions:  sessions,
		oidc:      oidc,
		jwtSecret: []byte(jwtSecret),
		jwtExpiry: jwtExpiry,
		log:       log,
	}
}

// StartLogin membuat state CSRF acak, menyimpannya ke Redis, dan mengembalikan URL redirect IdP.
func (s *AuthService) StartLogin(ctx context.Context) (string, error) {
	state, err := generateState()
	if err != nil {
		return "", fmt.Errorf("gagal membuat state CSRF: %w", err)
	}
	if err := s.sessions.SaveState(ctx, state); err != nil {
		return "", err
	}
	return s.oidc.AuthorizationURL(state)
}

// HandleCallback memvalidasi state CSRF, menukar code, upsert user, mencatat audit_logs, dan menerbitkan JWT.
func (s *AuthService) HandleCallback(ctx context.Context, state, code, ipAddress, userAgent string) (string, domain.AuthUser, error) {
	valid, err := s.sessions.ConsumeState(ctx, state)
	if err != nil {
		return "", domain.AuthUser{}, err
	}
	if !valid {
		return "", domain.AuthUser{}, ErrInvalidState
	}

	profile, err := s.oidc.ExchangeAndFetchProfile(ctx, code)
	if err != nil {
		return "", domain.AuthUser{}, err
	}

	previous, user, err := s.repo.UpsertUserBySSO(ctx, profile)
	if err != nil {
		return "", domain.AuthUser{}, err
	}

	if auditErr := s.repo.RecordAuditLog(ctx, domain.AuditLogEntry{
		ActorID:    user.ID,
		Action:     "AUTH_LOGIN_SSO",
		EntityType: "users",
		EntityID:   user.ID,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		OldData:    previous,
		NewData:    user,
	}); auditErr != nil {
		s.log.Warn("gagal mencatat audit log login SSO", slog.Any("error", auditErr))
	}

	token, err := s.SignToken(user)
	if err != nil {
		return "", domain.AuthUser{}, err
	}
	return token, user, nil
}

// Logout mencabut ID sesi (jti) di Redis dan mencatat audit log logout.
func (s *AuthService) Logout(ctx context.Context, tokenStr, ipAddress, userAgent string) error {
	if tokenStr == "" {
		return nil
	}
	claims, err := sharedmw.ParseSessionToken(tokenStr, s.jwtSecret)
	if err != nil {
		return nil
	}

	ttl := s.jwtExpiry
	if claims.ExpiresAt != nil {
		if remaining := time.Until(claims.ExpiresAt.Time); remaining > 0 {
			ttl = remaining
		}
	}

	if err := s.sessions.RevokeSession(ctx, claims.ID, ttl); err != nil {
		return err
	}

	if auditErr := s.repo.RecordAuditLog(ctx, domain.AuditLogEntry{
		ActorID:    claims.UserID,
		Action:     "AUTH_LOGOUT",
		EntityType: "users",
		EntityID:   claims.UserID,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		OldData:    map[string]string{"jti": claims.ID},
		NewData:    map[string]string{"revoked": "true"},
	}); auditErr != nil {
		s.log.Warn("gagal mencatat audit log logout", slog.Any("error", auditErr))
	}
	return nil
}

// SignToken menandatangani token JWT HS256 dengan jti unik.
func (s *AuthService) SignToken(user domain.AuthUser) (string, error) {
	if len(s.jwtSecret) == 0 {
		return "", errors.New("konfigurasi JWT_SECRET belum diisi")
	}

	now := time.Now()
	claims := sharedmw.SessionClaims{
		UserID:       user.ID,
		Roles:        user.Roles,
		Permissions:  user.Permissions,
		ScopeClassID: user.ScopeClassID,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.NewString(),
			Subject:   user.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.jwtExpiry)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("gagal menandatangani JWT: %w", err)
	}
	return signed, nil
}

// GetCurrentUser memuat ulang profil pengguna aktif beserta role dan izin terkininya.
func (s *AuthService) GetCurrentUser(ctx context.Context, userID string) (domain.AuthUser, error) {
	return s.repo.GetUserWithRoles(ctx, userID)
}

func generateState() (string, error) {
	buf := make([]byte, stateByteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
