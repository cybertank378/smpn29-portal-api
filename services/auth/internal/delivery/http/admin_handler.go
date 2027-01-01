package http

import (
	"log/slog"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

// AdminHandler menangani endpoint /api/v1/admin/* (RBAC & audit logs).
type AdminHandler struct {
	adminRepo domain.AdminRepository
	auditRepo domain.AuthRepository
}

// NewAdminHandler membuat instance AdminHandler baru.
func NewAdminHandler(adminRepo domain.AdminRepository, auditRepo domain.AuthRepository) *AdminHandler {
	return &AdminHandler{
		adminRepo: adminRepo,
		auditRepo: auditRepo,
	}
}

// RegisterRoutes mendaftarkan seluruh route admin yang dilindungi RequireAuth dan RequirePermission("admin:manage").
func (h *AdminHandler) RegisterRoutes(app *fiber.App, requireAuth fiber.Handler) {
	admin := app.Group("/api/v1/admin", requireAuth, sharedmw.RequirePermission("admin:manage"))

	admin.Get("/users", h.ListUsers)
	admin.Get("/users/:id", h.GetUser)
	admin.Patch("/users/:id/status", h.UpdateUserStatus)

	admin.Get("/roles", h.ListRoles)

	admin.Post("/user-roles", h.AssignUserRole)
	admin.Delete("/user-roles/:id", h.RevokeUserRole)

	admin.Get("/parent-links", h.ListParentLinks)
	admin.Post("/parent-links", h.CreateParentLink)
	admin.Delete("/parent-links/:id", h.DeleteParentLink)

	admin.Get("/audit-logs", h.ListAuditLogs)
}

func (h *AdminHandler) ListUsers(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.adminRepo.ListUsers(c.UserContext(), strings.TrimSpace(c.Query("search")), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "USER_LIST_ERROR", "Gagal memuat daftar pengguna.")
	}
	p.Total = total
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": items, "meta": p})
}

func (h *AdminHandler) GetUser(c *fiber.Ctx) error {
	detail, err := h.adminRepo.GetUserDetail(c.UserContext(), c.Params("id"))
	if err != nil {
		return writeError(c, fiber.StatusNotFound, "USER_NOT_FOUND", "Pengguna tidak ditemukan.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": detail})
}

func (h *AdminHandler) UpdateUserStatus(c *fiber.Ctx) error {
	actor, _ := sharedmw.CurrentPrincipal(c)
	var body struct {
		IsActive *bool `json:"isActive"`
	}
	if err := c.BodyParser(&body); err != nil || body.IsActive == nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_BODY", "Field isActive wajib disertakan.")
	}

	oldUser, newUser, err := h.adminRepo.UpdateUserStatus(c.UserContext(), c.Params("id"), *body.IsActive)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "USER_STATUS_ERROR", "Gagal memperbarui status pengguna.")
	}

	h.recordAudit(c, actor.ID, "ADMIN_UPDATE_USER_STATUS", "users", newUser.ID, oldUser, newUser)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": newUser})
}

func (h *AdminHandler) ListRoles(c *fiber.Ctx) error {
	roles, err := h.adminRepo.ListRoles(c.UserContext())
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ROLE_LIST_ERROR", "Gagal memuat daftar role sekolah.")
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": roles})
}

func (h *AdminHandler) AssignUserRole(c *fiber.Ctx) error {
	actor, _ := sharedmw.CurrentPrincipal(c)
	var body struct {
		UserID       string  `json:"userId"`
		RoleID       string  `json:"roleId"`
		ScopeClassID *string `json:"scopeClassId"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.UserID) == "" || strings.TrimSpace(body.RoleID) == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "userId dan roleId wajib diisi.")
	}

	assigned, err := h.adminRepo.AssignUserRole(c.UserContext(), body.UserID, body.RoleID, body.ScopeClassID)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "ASSIGN_ROLE_ERROR", "Gagal menetapkan role ke pengguna.")
	}

	h.recordAudit(c, actor.ID, "ADMIN_ASSIGN_ROLE", "user_roles", assigned.ID, nil, assigned)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": assigned})
}

func (h *AdminHandler) RevokeUserRole(c *fiber.Ctx) error {
	actor, _ := sharedmw.CurrentPrincipal(c)
	oldAssign, err := h.adminRepo.RevokeUserRole(c.UserContext(), c.Params("id"))
	if err != nil {
		return writeError(c, fiber.StatusNotFound, "USER_ROLE_NOT_FOUND", "Penetapan role tidak ditemukan.")
	}

	h.recordAudit(c, actor.ID, "ADMIN_REVOKE_ROLE", "user_roles", oldAssign.ID, oldAssign, nil)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"id": oldAssign.ID, "revoked": true}})
}

func (h *AdminHandler) ListParentLinks(c *fiber.Ctx) error {
	p := parsePagination(c)
	items, total, err := h.adminRepo.ListParentLinks(c.UserContext(), strings.TrimSpace(c.Query("parentUserId")), p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "PARENT_LINK_LIST_ERROR", "Gagal memuat relasi orang tua-anak.")
	}
	p.Total = total
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": items, "meta": p})
}

func (h *AdminHandler) CreateParentLink(c *fiber.Ctx) error {
	actor, _ := sharedmw.CurrentPrincipal(c)
	var body domain.ParentStudentLink
	if err := c.BodyParser(&body); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data relasi tidak valid.")
	}
	body.Relationship = strings.ToUpper(strings.TrimSpace(body.Relationship))
	if body.Relationship == "" {
		body.Relationship = "GUARDIAN"
	}
	if strings.TrimSpace(body.ParentUserID) == "" || strings.TrimSpace(body.StudentProfileID) == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "parentUserId dan studentProfileId wajib diisi.")
	}

	created, err := h.adminRepo.CreateParentLink(c.UserContext(), body)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "PARENT_LINK_CREATE_ERROR", "Gagal menyimpan relasi orang tua-anak.")
	}

	h.recordAudit(c, actor.ID, "ADMIN_CREATE_PARENT_LINK", "parent_student_links", created.ID, nil, created)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": created})
}

func (h *AdminHandler) DeleteParentLink(c *fiber.Ctx) error {
	actor, _ := sharedmw.CurrentPrincipal(c)
	deleted, err := h.adminRepo.DeleteParentLink(c.UserContext(), c.Params("id"))
	if err != nil {
		return writeError(c, fiber.StatusNotFound, "PARENT_LINK_NOT_FOUND", "Relasi orang tua-anak tidak ditemukan.")
	}

	h.recordAudit(c, actor.ID, "ADMIN_DELETE_PARENT_LINK", "parent_student_links", deleted.ID, deleted, nil)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": fiber.Map{"id": deleted.ID, "deleted": true}})
}

func (h *AdminHandler) ListAuditLogs(c *fiber.Ctx) error {
	p := parsePagination(c)
	filter := domain.AuditLogFilter{
		Action:   strings.TrimSpace(c.Query("action")),
		UserID:   strings.TrimSpace(c.Query("user_id")),
		DateFrom: strings.TrimSpace(c.Query("dateFrom")),
		DateTo:   strings.TrimSpace(c.Query("dateTo")),
	}
	logs, total, err := h.adminRepo.ListAuditLogs(c.UserContext(), filter, p)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "AUDIT_LOG_LIST_ERROR", "Gagal memuat daftar audit log.")
	}
	p.Total = total
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "data": logs, "meta": p})
}

func (h *AdminHandler) recordAudit(c *fiber.Ctx, actorID, action, entityType, entityID string, oldData, newData any) {
	if h.auditRepo == nil {
		return
	}
	if err := h.auditRepo.RecordAuditLog(c.UserContext(), domain.AuditLogEntry{
		ActorID:    actorID,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		IPAddress:  c.IP(),
		UserAgent:  c.Get("User-Agent"),
		OldData:    oldData,
		NewData:    newData,
	}); err != nil {
		slog.Warn("gagal mencatat audit log admin", slog.String("action", action), slog.Any("error", err))
	}
}

func parsePagination(c *fiber.Ctx) domain.Pagination {
	page, err := strconv.Atoi(c.Query("page", "1"))
	if err != nil || page < 1 {
		page = 1
	}
	limit, err := strconv.Atoi(c.Query("limit", "20"))
	if err != nil || limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return domain.Pagination{Page: page, Limit: limit}
}
