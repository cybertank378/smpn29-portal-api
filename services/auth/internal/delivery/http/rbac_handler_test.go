package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	authpg "github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

type stubRBACRepo struct {
	updateErr error
	deleteErr error
	createErr error
}

func (s *stubRBACRepo) ListPermissions(_ context.Context) ([]authpg.PermissionRecord, error) {
	return []authpg.PermissionRecord{
		{ID: "p-1", Code: "admin.manage", Module: "Admin", Name: "Kelola Admin", IsSensitive: true},
		{ID: "p-2", Code: "counseling.read", Module: "Counseling", Name: "Baca Log BK", IsSensitive: true},
	}, nil
}
func (s *stubRBACRepo) ListRolesWithPermissions(_ context.Context) ([]authpg.RoleWithPermissions, error) {
	return []authpg.RoleWithPermissions{
		{ID: "r-admin", Code: "ADMIN", Name: "Administrator", IsSystem: true, IsActive: true, UserCount: 1, Permissions: []string{"*"}},
	}, nil
}
func (s *stubRBACRepo) CreateRole(_ context.Context, input authpg.CreateRoleInput) (authpg.RoleWithPermissions, error) {
	if s.createErr != nil {
		return authpg.RoleWithPermissions{}, s.createErr
	}
	return authpg.RoleWithPermissions{ID: "r-custom", Code: input.Code, Name: input.Name, IsSystem: false, IsActive: true, Permissions: []string{"dashboard.view"}}, nil
}
func (s *stubRBACRepo) UpdateRole(_ context.Context, id string, input authpg.UpdateRoleInput) (authpg.RoleWithPermissions, error) {
	if s.updateErr != nil {
		return authpg.RoleWithPermissions{}, s.updateErr
	}
	return authpg.RoleWithPermissions{ID: id, Name: input.Name, IsActive: true}, nil
}
func (s *stubRBACRepo) ReplaceRolePermissions(_ context.Context, _ string, _ []string) ([]string, error) {
	return []string{"dashboard.view", "schedules.read"}, nil
}
func (s *stubRBACRepo) DeleteRole(_ context.Context, _ string) error {
	return s.deleteErr
}

type stubRBACAuditRepo struct {
	domain.AuthRepository
	lastAction string
}

func (a *stubRBACAuditRepo) RecordAuditLog(_ context.Context, entry domain.AuditLogEntry) error {
	a.lastAction = entry.Action
	return nil
}

func TestRBACRoutes_CRUDAndProtections(t *testing.T) {
	authAs := func(perms ...string) fiber.Handler {
		return func(c *fiber.Ctx) error {
			c.Locals(sharedmw.PrincipalContextKey, sharedmw.Principal{ID: "admin-1", Permissions: perms})
			return c.Next()
		}
	}

	repo := &stubRBACRepo{}
	auditRepo := &stubRBACAuditRepo{}
	app := fiber.New()
	RegisterRBACRoutes(app, authAs("admin.manage"), repo, auditRepo, nil)

	// Non-admin -> 403
	appDenied := fiber.New()
	RegisterRBACRoutes(appDenied, authAs("dashboard.view"), repo, auditRepo, nil)
	resp, _ := appDenied.Test(httptest.NewRequest(http.MethodGet, "/api/v1/admin/permissions", nil))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}

	// GET permissions grouped -> 200
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/admin/permissions", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 permissions, got %d", resp.StatusCode)
	}

	// GET roles -> 200
	resp, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/admin/roles", nil))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 roles, got %d", resp.StatusCode)
	}

	// POST role custom -> 201
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/roles", bytes.NewReader([]byte(`{"code":"COORDINATOR_CBT","name":"Koordinator CBT","permissionIds":["p-1"]}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 create role, got %d", resp.StatusCode)
	}

	// PATCH deactivate ADMIN -> 400
	repo.updateErr = authpg.ErrCannotDeactivateAdmin
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/roles/r-admin", bytes.NewReader([]byte(`{"name":"Admin","isActive":false}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 deactivate ADMIN, got %d", resp.StatusCode)
	}

	// PUT role permissions -> 200 + audit log
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/roles/r-custom/permissions", bytes.NewReader([]byte(`{"permissionIds":["p-1"]}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 update role perms, got %d", resp.StatusCode)
	}
	if auditRepo.lastAction != "ADMIN_UPDATE_ROLE_PERMISSIONS" {
		t.Fatalf("expected audit action ADMIN_UPDATE_ROLE_PERMISSIONS, got %s", auditRepo.lastAction)
	}

	// DELETE system role -> 400 SYSTEM_ROLE_PROTECTED
	repo.deleteErr = authpg.ErrSystemRoleProtected
	resp, _ = app.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/admin/roles/r-admin", nil))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 system role protected, got %d", resp.StatusCode)
	}

	// DELETE in-use role -> 409 ROLE_IN_USE
	repo.deleteErr = authpg.ErrRoleInUse
	resp, _ = app.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/admin/roles/r-custom", nil))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 role in use, got %d", resp.StatusCode)
	}
}
