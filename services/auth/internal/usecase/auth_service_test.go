package usecase

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

type fakeRepo struct {
	previous *domain.User
	user     domain.AuthUser
	audits   []domain.AuditLogEntry
}

func (f *fakeRepo) UpsertUserBySSO(_ context.Context, profile domain.OIDCProfile) (*domain.User, domain.AuthUser, error) {
	u := f.user
	u.Username = profile.Username
	u.Email = profile.Email
	u.FullName = profile.FullName
	return f.previous, u, nil
}

func (f *fakeRepo) GetUserWithRoles(_ context.Context, userID string) (domain.AuthUser, error) {
	if f.user.ID != userID {
		return domain.AuthUser{}, errors.New("not found")
	}
	return f.user, nil
}

func (f *fakeRepo) RecordAuditLog(_ context.Context, entry domain.AuditLogEntry) error {
	f.audits = append(f.audits, entry)
	return nil
}

type fakeSessionStore struct {
	states  map[string]bool
	revoked map[string]bool
}

func newFakeSessionStore() *fakeSessionStore {
	return &fakeSessionStore{
		states:  make(map[string]bool),
		revoked: make(map[string]bool),
	}
}

func (s *fakeSessionStore) SaveState(_ context.Context, state string) error {
	s.states[state] = true
	return nil
}

func (s *fakeSessionStore) ConsumeState(_ context.Context, state string) (bool, error) {
	if !s.states[state] {
		return false, nil
	}
	delete(s.states, state)
	return true, nil
}

func (s *fakeSessionStore) RevokeSession(_ context.Context, jti string, _ time.Duration) error {
	s.revoked[jti] = true
	return nil
}

func (s *fakeSessionStore) IsSessionRevoked(_ context.Context, jti string) (bool, error) {
	return s.revoked[jti], nil
}

type fakeOIDC struct {
	profile domain.OIDCProfile
}

func (o *fakeOIDC) AuthorizationURL(state string) (string, error) {
	return "https://sso.smpn29jkt.sch.id/authorize?state=" + state, nil
}

func (o *fakeOIDC) ExchangeAndFetchProfile(_ context.Context, _ string) (domain.OIDCProfile, error) {
	return o.profile, nil
}

func TestAuthServiceLoginCallbackLogoutAndAudit(t *testing.T) {
	scope := "class-7a"
	repo := &fakeRepo{
		previous: &domain.User{ID: "user-1", Username: "old.name"},
		user: domain.AuthUser{
			ID:           "user-1",
			Roles:        []string{"HOMEROOM_TEACHER"},
			Permissions:  domain.PermissionsForRoles([]string{"HOMEROOM_TEACHER"}),
			ScopeClassID: &scope,
		},
	}
	store := newFakeSessionStore()
	oidcProv := &fakeOIDC{
		profile: domain.OIDCProfile{
			Sub:      "sub-1",
			Username: "budi.guru",
			Email:    "budi@smpn29jkt.sch.id",
			FullName: "Budi Guru",
		},
	}
	silentLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	secret := "test-jwt-secret-key-min-32-chars!"
	svc := NewAuthService(repo, store, oidcProv, secret, time.Hour, silentLog)

	// 1. StartLogin
	url, err := svc.StartLogin(context.Background())
	if err != nil {
		t.Fatalf("StartLogin gagal: %v", err)
	}
	state := strings.Split(url, "state=")[1]

	// 2. Callback
	token, user, err := svc.HandleCallback(context.Background(), state, "code-123", "10.0.0.5", "GoTest/1.0")
	if err != nil {
		t.Fatalf("HandleCallback gagal: %v", err)
	}
	if user.Username != "budi.guru" || user.ScopeClassID == nil || *user.ScopeClassID != "class-7a" {
		t.Fatalf("user tidak sesuai: %+v", user)
	}
	if len(repo.audits) != 1 || repo.audits[0].Action != "AUTH_LOGIN_SSO" || repo.audits[0].IPAddress != "10.0.0.5" {
		t.Fatalf("audit log login tidak tercatat sesuai: %+v", repo.audits)
	}

	// 3. Replay state ditolak
	if _, _, err := svc.HandleCallback(context.Background(), state, "code-123", "10.0.0.5", "GoTest/1.0"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("replay state seharusnya ditolak, dapat: %v", err)
	}

	// 4. Logout mencabut jti di Redis & mencatat audit log
	claims, err := sharedmw.ParseSessionToken(token, []byte(secret))
	if err != nil {
		t.Fatalf("ParseSessionToken gagal: %v", err)
	}
	if err := svc.Logout(context.Background(), token, "10.0.0.5", "GoTest/1.0"); err != nil {
		t.Fatalf("Logout gagal: %v", err)
	}
	revoked, err := store.IsSessionRevoked(context.Background(), claims.ID)
	if err != nil || !revoked {
		t.Fatalf("sesi seharusnya sudah dicabut di Redis (jti=%s)", claims.ID)
	}
	if len(repo.audits) != 2 || repo.audits[1].Action != "AUTH_LOGOUT" {
		t.Fatalf("audit log logout tidak tercatat sesuai: %+v", repo.audits)
	}
}
