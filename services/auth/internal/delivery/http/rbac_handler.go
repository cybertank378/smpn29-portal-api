package http

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"
	goredis "github.com/redis/go-redis/v9"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	authpg "github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/adapter/postgres"
	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

// RBACRepository mendefinisikan operasi manajemen role & permission berbasis database.
type RBACRepository interface {
	ListPermissions(ctx context.Context) ([]authpg.PermissionRecord, error)
	ListRolesWithPermissions(ctx context.Context) ([]authpg.RoleWithPermissions, error)
	CreateRole(ctx context.Context, input authpg.CreateRoleInput) (authpg.RoleWithPermissions, error)
	UpdateRole(ctx context.Context, id string, input authpg.UpdateRoleInput) (authpg.RoleWithPermissions, error)
	ReplaceRolePermissions(ctx context.Context, roleID string, permissionIDs []string) ([]string, error)
	DeleteRole(ctx context.Context, id string) error
}

// RegisterRBACRoutes mendaftarkan endpoint CRUD Role & Permission Management untuk frontend admin.
func RegisterRBACRoutes(app *fiber.App, requireAuth fiber.Handler, repo RBACRepository, auditRepo domain.AuthRepository, rdb *goredis.Client) {
	admin := app.Group("/api/v1/admin", requireAuth, sharedmw.RequirePermission("admin.manage"))

	invalidateRoleCache := func(ctx context.Context, roleID string) {
		if rdb == nil {
			return
		}
		if err := rdb.Del(ctx, "rbac:role:"+roleID+":perms", "rbac:roles:all").Err(); err != nil {
			slog.Warn("gagal invalidasi cache RBAC Redis", slog.String("roleId", roleID), slog.Any("error", err))
		}
	}

	admin.Get("/permissions", func(c *fiber.Ctx) error {
		items, err := repo.ListPermissions(c.UserContext())
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "PERMISSION_LIST_ERROR", "Gagal memuat daftar permission.")
		}
		grouped := make(map[string][]authpg.PermissionRecord)
		for _, item := range items {
			grouped[item.Module] = append(grouped[item.Module], item)
		}
		return response.OKWithMeta(c, grouped, fiber.Map{"total": len(items)})
	})

	admin.Get("/roles", func(c *fiber.Ctx) error {
		items, err := repo.ListRolesWithPermissions(c.UserContext())
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "ROLE_LIST_ERROR", "Gagal memuat daftar role.")
		}
		return response.OK(c, items)
	})

	admin.Post("/roles", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body authpg.CreateRoleInput
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data role tidak valid.")
		}
		body.Code = strings.ToUpper(strings.TrimSpace(body.Code))
		body.Name = strings.TrimSpace(body.Name)
		if body.Code == "" || body.Name == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "code dan name wajib diisi.")
		}
		created, err := repo.CreateRole(c.UserContext(), body)
		if err != nil {
			if errors.Is(err, authpg.ErrRoleDuplicateCode) {
				return response.Error(c, fiber.StatusConflict, "DUPLICATE_ROLE_CODE", "Kode role sudah digunakan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "ROLE_CREATE_ERROR", "Gagal membuat role baru.")
		}
		invalidateRoleCache(c.UserContext(), created.ID)
		if auditRepo != nil {
			_ = auditRepo.RecordAuditLog(c.UserContext(), domain.AuditLogEntry{
				ActorID: p.ID, Action: "ADMIN_CREATE_ROLE", EntityType: "role", EntityID: created.ID,
				IPAddress: c.IP(), UserAgent: c.Get(fiber.HeaderUserAgent), NewData: created,
			})
		}
		return response.Success(c, fiber.StatusCreated, created, nil)
	})

	admin.Patch("/roles/:id", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		roleID := c.Params("id")
		var body authpg.UpdateRoleInput
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format perubahan role tidak valid.")
		}
		body.Name = strings.TrimSpace(body.Name)
		if body.Name == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "name wajib diisi.")
		}
		updated, err := repo.UpdateRole(c.UserContext(), roleID, body)
		if err != nil {
			if errors.Is(err, authpg.ErrCannotDeactivateAdmin) {
				return response.Error(c, fiber.StatusBadRequest, "CANNOT_DEACTIVATE_ADMIN", "Role ADMIN tidak dapat dinonaktifkan.")
			}
			if errors.Is(err, authpg.ErrRoleNotFound) {
				return response.Error(c, fiber.StatusNotFound, "ROLE_NOT_FOUND", "Role tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "ROLE_UPDATE_ERROR", "Gagal memperbarui role.")
		}
		invalidateRoleCache(c.UserContext(), roleID)
		if auditRepo != nil {
			_ = auditRepo.RecordAuditLog(c.UserContext(), domain.AuditLogEntry{
				ActorID: p.ID, Action: "ADMIN_UPDATE_ROLE", EntityType: "role", EntityID: roleID,
				IPAddress: c.IP(), UserAgent: c.Get(fiber.HeaderUserAgent), NewData: updated,
			})
		}
		return response.OK(c, updated)
	})

	admin.Put("/roles/:id/permissions", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		roleID := c.Params("id")
		var body struct {
			PermissionIDs []string `json:"permissionIds"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format daftar permission tidak valid.")
		}
		perms, err := repo.ReplaceRolePermissions(c.UserContext(), roleID, body.PermissionIDs)
		if err != nil {
			if errors.Is(err, authpg.ErrRoleNotFound) {
				return response.Error(c, fiber.StatusNotFound, "ROLE_NOT_FOUND", "Role tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "ROLE_PERMISSIONS_UPDATE_ERROR", "Gagal memperbarui matriks permission role.")
		}
		invalidateRoleCache(c.UserContext(), roleID)
		if auditRepo != nil {
			_ = auditRepo.RecordAuditLog(c.UserContext(), domain.AuditLogEntry{
				ActorID: p.ID, Action: "ADMIN_UPDATE_ROLE_PERMISSIONS", EntityType: "role", EntityID: roleID,
				IPAddress: c.IP(), UserAgent: c.Get(fiber.HeaderUserAgent),
				NewData: fiber.Map{"permissionIds": body.PermissionIDs, "permissions": perms},
			})
		}
		return response.OK(c, fiber.Map{"roleId": roleID, "permissions": perms})
	})

	admin.Delete("/roles/:id", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		roleID := c.Params("id")
		if err := repo.DeleteRole(c.UserContext(), roleID); err != nil {
			if errors.Is(err, authpg.ErrSystemRoleProtected) {
				return response.Error(c, fiber.StatusBadRequest, "SYSTEM_ROLE_PROTECTED", "Role sistem bawaan tidak dapat dihapus.")
			}
			if errors.Is(err, authpg.ErrRoleInUse) {
				return response.Error(c, fiber.StatusConflict, "ROLE_IN_USE", "Role tidak dapat dihapus karena masih digunakan oleh pengguna.")
			}
			if errors.Is(err, authpg.ErrRoleNotFound) {
				return response.Error(c, fiber.StatusNotFound, "ROLE_NOT_FOUND", "Role tidak ditemukan.")
			}
			return response.Error(c, fiber.StatusInternalServerError, "ROLE_DELETE_ERROR", "Gagal menghapus role.")
		}
		invalidateRoleCache(c.UserContext(), roleID)
		if auditRepo != nil {
			_ = auditRepo.RecordAuditLog(c.UserContext(), domain.AuditLogEntry{
				ActorID: p.ID, Action: "ADMIN_DELETE_ROLE", EntityType: "role", EntityID: roleID,
				IPAddress: c.IP(), UserAgent: c.Get(fiber.HeaderUserAgent),
			})
		}
		return response.OK(c, fiber.Map{"id": roleID, "deleted": true})
	})
}
