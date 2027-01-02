package domain

import (
	"context"
	"slices"
	"time"
)

// User merepresentasikan entitas tabel users.
type User struct {
	ID        string    `json:"id"`
	SSOSub    string    `json:"ssoSub"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	FullName  string    `json:"fullName"`
	IsActive  bool      `json:"isActive"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Role merepresentasikan entitas tabel roles.
type Role struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// UserRole merepresentasikan penetapan role terhadap user dengan cakupan kelas opsional.
type UserRole struct {
	ID           string    `json:"id"`
	UserID       string    `json:"userId"`
	RoleID       string    `json:"roleId"`
	RoleCode     string    `json:"roleCode"`
	ScopeClassID *string   `json:"scopeClassId,omitempty"`
	AssignedAt   time.Time `json:"assignedAt"`
}

// AuthUser adalah kontrak profil pengguna terautentikasi untuk smpn29-portal-web.
type AuthUser struct {
	ID           string   `json:"id"`
	Username     string   `json:"username"`
	FullName     string   `json:"fullName"`
	Email        string   `json:"email"`
	Roles        []string `json:"roles"`
	Permissions  []string `json:"permissions"`
	ScopeClassID *string  `json:"scopeClassId,omitempty"`
}

// OIDCProfile adalah klaim identitas pengguna dari IdP OIDC sekolah.
type OIDCProfile struct {
	Sub      string
	Username string
	Email    string
	FullName string
}

// AuditLog merepresentasikan satu baris pada tabel audit_logs.
type AuditLog struct {
	ID         int64          `json:"id"`
	ActorID    *string        `json:"actorId,omitempty"`
	Action     string         `json:"action"`
	EntityType string         `json:"entityType"`
	EntityID   *string        `json:"entityId,omitempty"`
	IPAddress  *string        `json:"ipAddress,omitempty"`
	UserAgent  *string        `json:"userAgent,omitempty"`
	Metadata   map[string]any `json:"metadata"`
	CreatedAt  time.Time      `json:"createdAt"`
}

// ParentStudentLink merepresentasikan relasi orang tua/wali dengan siswa.
type ParentStudentLink struct {
	ID               string    `json:"id"`
	ParentUserID     string    `json:"parentUserId"`
	StudentProfileID string    `json:"studentProfileId"`
	Relationship     string    `json:"relationship"`
	IsPrimary        bool      `json:"isPrimary"`
	CreatedAt        time.Time `json:"createdAt"`
}

// UserDetail menyertakan profil user beserta daftar penetapan multi-role.
type UserDetail struct {
	User
	Assignments []UserRole `json:"assignments"`
}

// Pagination menyimpan parameter offset pagination.
type Pagination struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// Offset mengembalikan SQL OFFSET dari Page dan Limit.
func (p Pagination) Offset() int {
	if p.Page <= 1 {
		return 0
	}
	return (p.Page - 1) * p.Limit
}

// AuditLogFilter menyimpan filter opsional untuk GET /api/v1/admin/audit-logs.
type AuditLogFilter struct {
	Action   string
	UserID   string
	DateFrom string
	DateTo   string
}

// AdminRepository mendefinisikan operasi CRUD RBAC & audit log untuk /api/v1/admin/*.
type AdminRepository interface {
	ListUsers(ctx context.Context, search string, p Pagination) ([]User, int, error)
	GetUserDetail(ctx context.Context, userID string) (UserDetail, error)
	UpdateUserStatus(ctx context.Context, userID string, isActive bool) (oldUser User, newUser User, err error)
	ListRoles(ctx context.Context) ([]Role, error)
	AssignUserRole(ctx context.Context, userID, roleID string, scopeClassID *string) (UserRole, error)
	RevokeUserRole(ctx context.Context, assignmentID string) (UserRole, error)
	ListParentLinks(ctx context.Context, parentUserID string, p Pagination) ([]ParentStudentLink, int, error)
	CreateParentLink(ctx context.Context, link ParentStudentLink) (ParentStudentLink, error)
	DeleteParentLink(ctx context.Context, linkID string) (ParentStudentLink, error)
	ListAuditLogs(ctx context.Context, filter AuditLogFilter, p Pagination) ([]AuditLog, int, error)
}

// AuditLogEntry menyimpan payload pencatatan audit keamanan.
type AuditLogEntry struct {
	ActorID    string
	Action     string
	EntityType string
	EntityID   string
	IPAddress  string
	UserAgent  string
	OldData    any
	NewData    any
}

// AuthRepository mendefinisikan operasi database untuk microservice auth-service.
type AuthRepository interface {
	UpsertUserBySSO(ctx context.Context, profile OIDCProfile) (*User, AuthUser, error)
	GetUserWithRoles(ctx context.Context, userID string) (AuthUser, error)
	RecordAuditLog(ctx context.Context, entry AuditLogEntry) error
}

// SessionStore menyimpan state CSRF OIDC dan daftar sesi (jti) yang dicabut di Redis.
type SessionStore interface {
	SaveState(ctx context.Context, state string) error
	ConsumeState(ctx context.Context, state string) (bool, error)
	RevokeSession(ctx context.Context, jti string, ttl time.Duration) error
	IsSessionRevoked(ctx context.Context, jti string) (bool, error)
}

// OIDCProvider mendefinisikan kontrak integrasi dengan Identity Provider OIDC.
type OIDCProvider interface {
	AuthorizationURL(state string) (string, error)
	ExchangeAndFetchProfile(ctx context.Context, code string) (OIDCProfile, error)
}

// HasPermission memeriksa apakah user memiliki izin tertentu atau wildcard "*".
func (u AuthUser) HasPermission(perm string) bool {
	return slices.Contains(u.Permissions, "*") || slices.Contains(u.Permissions, perm)
}

var rolePermissionsMap = map[string][]string{
	"ADMIN":                          {"*"},
	"PRINCIPAL":                      {"dashboard.view", "executive.view", "approvals.manage", "class.all", "reports.view", "counseling.read", "finance.read"},
	"TREASURER":                      {"dashboard.view", "finance.manage", "finance.read", "reports.view"},
	"VICE_PRINCIPAL_CURRICULUM":      {"dashboard.view", "curriculum.manage", "schedules.manage", "class.all", "reports.view"},
	"VICE_PRINCIPAL_STUDENT_AFFAIRS": {"dashboard.view", "students.manage", "discipline.manage", "extracurriculars.manage", "class.all"},
	"VICE_PRINCIPAL_FACILITIES":      {"dashboard.view", "facilities.manage", "assets.manage", "bookings.manage"},
	"VICE_PRINCIPAL_PR":              {"dashboard.view", "cms.manage", "feedbacks.manage", "alumni.manage"},
	"TEACHER":                        {"dashboard.view", "schedules.read", "journals.write", "attendance.write", "documents.write"},
	"HOMEROOM_TEACHER":               {"dashboard.view", "schedules.read", "attendance.write", "class.read", "reports.view"},
	"COUNSELOR":                      {"dashboard.view", "counseling.read", "counseling.write", "class.all"},
	"ADMIN_STAFF":                    {"dashboard.view", "students.manage", "staff.manage", "letters.manage", "class.all"},
	"LIBRARIAN":                      {"dashboard.view", "library.manage"},
	"LAB_STAFF":                      {"dashboard.view", "assets.manage", "facilities.manage"},
	"STUDENT":                        {"dashboard.view", "profile.read", "schedules.read", "attendance.read", "reports.read"},
	"PARENT":                         {"dashboard.view", "children.read", "attendance.read", "reports.read"},
}

// PermissionsForRoles menggabungkan daftar izin unik berdasarkan kode role.
func PermissionsForRoles(roles []string) []string {
	seen := make(map[string]struct{})
	perms := make([]string, 0)
	for _, role := range roles {
		for _, perm := range rolePermissionsMap[role] {
			if _, ok := seen[perm]; !ok {
				seen[perm] = struct{}{}
				perms = append(perms, perm)
			}
		}
	}
	slices.Sort(perms)
	return perms
}
