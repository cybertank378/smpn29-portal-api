package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

const queryTimeout = 5 * time.Second

// AuthRepository mengimplementasikan domain.AuthRepository dengan pgxpool (PgBouncer mode transaction).
type AuthRepository struct {
	pool *pgxpool.Pool
}

// NewAuthRepository membuat instance AuthRepository baru.
func NewAuthRepository(pool *pgxpool.Pool) *AuthRepository {
	return &AuthRepository{pool: pool}
}

// UpsertUserBySSO mengambil snapshot lama (jika ada), melakukan upsert user dari OIDC,
// lalu memuat seluruh user_roles + scope_class_id.
func (r *AuthRepository) UpsertUserBySSO(ctx context.Context, profile domain.OIDCProfile) (*domain.User, domain.AuthUser, error) {
	if r.pool == nil {
		return nil, domain.AuthUser{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}

	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var previous *domain.User
	var prev domain.User
	prevErr := r.pool.QueryRow(qCtx, `
		SELECT id::text, sso_sub, username, email, full_name, is_active, created_at, updated_at
		FROM users
		WHERE sso_sub = $1
	`, profile.Sub).Scan(
		&prev.ID, &prev.SSOSub, &prev.Username, &prev.Email, &prev.FullName,
		&prev.IsActive, &prev.CreatedAt, &prev.UpdatedAt,
	)
	if prevErr == nil {
		previous = &prev
	} else if !errors.Is(prevErr, pgx.ErrNoRows) {
		return nil, domain.AuthUser{}, fmt.Errorf("gagal membaca data pengguna lama: %w", prevErr)
	}

	var authUser domain.AuthUser
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO users (sso_sub, username, email, full_name, is_active)
		VALUES ($1, $2, $3, $4, TRUE)
		ON CONFLICT (sso_sub) DO UPDATE SET
			username   = EXCLUDED.username,
			email      = EXCLUDED.email,
			full_name  = EXCLUDED.full_name,
			updated_at = NOW()
		RETURNING id::text, username, full_name, email
	`, profile.Sub, profile.Username, profile.Email, profile.FullName).Scan(
		&authUser.ID, &authUser.Username, &authUser.FullName, &authUser.Email,
	)
	if err != nil {
		return nil, domain.AuthUser{}, fmt.Errorf("gagal melakukan upsert pengguna OIDC: %w", err)
	}

	if err := r.loadRoles(qCtx, &authUser); err != nil {
		return nil, domain.AuthUser{}, err
	}

	return previous, authUser, nil
}

// GetUserWithRoles memuat profil user aktif beserta role, izin, dan scope kelas.
func (r *AuthRepository) GetUserWithRoles(ctx context.Context, userID string) (domain.AuthUser, error) {
	if r.pool == nil {
		return domain.AuthUser{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}

	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var user domain.AuthUser
	err := r.pool.QueryRow(qCtx, `
		SELECT id::text, username, full_name, email
		FROM users
		WHERE id = $1::uuid AND is_active = TRUE
	`, userID).Scan(&user.ID, &user.Username, &user.FullName, &user.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AuthUser{}, fmt.Errorf("pengguna tidak ditemukan atau tidak aktif: %w", err)
		}
		return domain.AuthUser{}, fmt.Errorf("gagal memuat profil pengguna: %w", err)
	}

	if err := r.loadRoles(qCtx, &user); err != nil {
		return domain.AuthUser{}, err
	}
	return user, nil
}

// RecordAuditLog mencatat aktivitas keamanan ke audit_logs termasuk old_data, new_data, dan ip_address.
func (r *AuthRepository) RecordAuditLog(ctx context.Context, entry domain.AuditLogEntry) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}

	meta := map[string]any{
		"old_data": entry.OldData,
		"new_data": entry.NewData,
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("gagal menyusun metadata audit log: %w", err)
	}

	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	_, err = r.pool.Exec(qCtx, `
		INSERT INTO audit_logs (actor_id, action, entity_type, entity_id, ip_address, user_agent, metadata)
		VALUES (NULLIF($1, '')::uuid, $2, $3, $4, NULLIF($5, '')::inet, $6, $7::jsonb)
	`, entry.ActorID, entry.Action, entry.EntityType, entry.EntityID, entry.IPAddress, entry.UserAgent, string(metaJSON))
	if err != nil {
		return fmt.Errorf("gagal menyimpan audit log: %w", err)
	}
	return nil
}

func (r *AuthRepository) loadRoles(ctx context.Context, user *domain.AuthUser) error {
	rows, err := r.pool.Query(ctx, `
		SELECT ro.code, ur.scope_class_id::text
		FROM user_roles ur
		INNER JOIN roles ro ON ro.id = ur.role_id
		WHERE ur.user_id = $1::uuid AND ro.is_active = TRUE
		ORDER BY ro.code ASC
	`, user.ID)
	if err != nil {
		return fmt.Errorf("gagal memuat user_roles: %w", err)
	}
	defer rows.Close()

	roleSet := make(map[string]struct{})
	roles := make([]string, 0)
	var scopeClassID *string

	for rows.Next() {
		var code string
		var scope *string
		if err := rows.Scan(&code, &scope); err != nil {
			return fmt.Errorf("gagal membaca baris user_roles: %w", err)
		}
		if _, exists := roleSet[code]; !exists {
			roleSet[code] = struct{}{}
			roles = append(roles, code)
		}
		if scopeClassID == nil && scope != nil && *scope != "" {
			v := *scope
			scopeClassID = &v
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("kesalahan iterasi user_roles: %w", err)
	}

	// Muat seluruh permission langsung dari PostgreSQL (Database-Driven RBAC)
	permRows, err := r.pool.Query(ctx, `
		SELECT DISTINCT p.code
		FROM user_roles ur
		INNER JOIN roles ro ON ro.id = ur.role_id
		INNER JOIN role_permissions rp ON rp.role_id = ro.id
		INNER JOIN permissions p ON p.id = rp.permission_id
		WHERE ur.user_id = $1::uuid AND ro.is_active = TRUE
		ORDER BY p.code ASC
	`, user.ID)
	if err != nil {
		return fmt.Errorf("gagal memuat role_permissions: %w", err)
	}
	defer permRows.Close()

	perms := make([]string, 0)
	for permRows.Next() {
		var code string
		if err := permRows.Scan(&code); err != nil {
			return fmt.Errorf("gagal membaca baris permission: %w", err)
		}
		perms = append(perms, code)
	}
	if err := permRows.Err(); err != nil {
		return fmt.Errorf("kesalahan iterasi permission: %w", err)
	}

	user.Roles = roles
	user.Permissions = perms
	user.ScopeClassID = scopeClassID
	return nil
}
