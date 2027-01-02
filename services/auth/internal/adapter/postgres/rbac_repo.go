package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrSystemRoleProtected dikembalikan saat mencoba menghapus role sistem bawaan.
	ErrSystemRoleProtected = errors.New("role sistem tidak dapat dihapus")
	// ErrCannotDeactivateAdmin dikembalikan saat mencoba menonaktifkan role ADMIN.
	ErrCannotDeactivateAdmin = errors.New("role ADMIN tidak dapat dinonaktifkan")
	// ErrRoleInUse dikembalikan saat mencoba menghapus role yang masih dipakai di user_roles.
	ErrRoleInUse = errors.New("role masih digunakan oleh pengguna")
	// ErrRoleDuplicateCode dikembalikan saat kode role sudah ada.
	ErrRoleDuplicateCode = errors.New("kode role sudah digunakan")
	// ErrRoleNotFound dikembalikan saat role tidak ditemukan.
	ErrRoleNotFound = errors.New("role tidak ditemukan")
)

// PermissionRecord merepresentasikan satu baris tabel permissions.
type PermissionRecord struct {
	ID          string  `json:"id"`
	Code        string  `json:"code"`
	Module      string  `json:"module"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	IsSensitive bool    `json:"isSensitive"`
}

// RoleWithPermissions merepresentasikan role lengkap dengan izin & jumlah pengguna.
type RoleWithPermissions struct {
	ID          string   `json:"id"`
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Description *string  `json:"description,omitempty"`
	IsSystem    bool     `json:"isSystem"`
	IsActive    bool     `json:"isActive"`
	UserCount   int64    `json:"userCount"`
	Permissions []string `json:"permissions"`
}

// CreateRoleInput adalah payload pembuatan role custom baru.
type CreateRoleInput struct {
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	Description   *string  `json:"description,omitempty"`
	PermissionIDs []string `json:"permissionIds"`
}

// UpdateRoleInput adalah payload perubahan metadata role.
type UpdateRoleInput struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	IsActive    *bool   `json:"isActive,omitempty"`
}

// ListPermissions mengembalikan seluruh permission resmi terurut per module & code.
func (r *AuthRepository) ListPermissions(ctx context.Context) ([]PermissionRecord, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, code, module, name, description, is_sensitive
		FROM permissions
		ORDER BY module ASC, code ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat permissions: %w", err)
	}
	defer rows.Close()

	items := make([]PermissionRecord, 0)
	for rows.Next() {
		var p PermissionRecord
		if err := rows.Scan(&p.ID, &p.Code, &p.Module, &p.Name, &p.Description, &p.IsSensitive); err != nil {
			return nil, fmt.Errorf("gagal memindai permission: %w", err)
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

// ListRolesWithPermissions mengambil seluruh role beserta array permission code dan jumlah userCount.
func (r *AuthRepository) ListRolesWithPermissions(ctx context.Context) ([]RoleWithPermissions, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT ro.id::text, ro.code, ro.name, ro.description, ro.is_system, ro.is_active,
		       COALESCE((SELECT COUNT(*) FROM user_roles ur WHERE ur.role_id = ro.id), 0) AS user_count,
		       COALESCE((
		           SELECT ARRAY_AGG(p.code ORDER BY p.code)
		           FROM role_permissions rp
		           INNER JOIN permissions p ON p.id = rp.permission_id
		           WHERE rp.role_id = ro.id
		       ), ARRAY[]::text[]) AS perms
		FROM roles ro
		ORDER BY ro.is_system DESC, ro.code ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar role: %w", err)
	}
	defer rows.Close()

	items := make([]RoleWithPermissions, 0)
	for rows.Next() {
		var ro RoleWithPermissions
		if err := rows.Scan(&ro.ID, &ro.Code, &ro.Name, &ro.Description, &ro.IsSystem, &ro.IsActive, &ro.UserCount, &ro.Permissions); err != nil {
			return nil, fmt.Errorf("gagal memindai role: %w", err)
		}
		if ro.Permissions == nil {
			ro.Permissions = []string{}
		}
		items = append(items, ro)
	}
	return items, rows.Err()
}

// CreateRole membuat role custom baru beserta relasi role_permissions awal dalam 1 transaksi DB.
func (r *AuthRepository) CreateRole(ctx context.Context, input CreateRoleInput) (RoleWithPermissions, error) {
	if r.pool == nil {
		return RoleWithPermissions{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return RoleWithPermissions{}, fmt.Errorf("gagal memulai transaksi create role: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	var created RoleWithPermissions
	desc := ""
	if input.Description != nil {
		desc = strings.TrimSpace(*input.Description)
	}
	err = tx.QueryRow(qCtx, `
		INSERT INTO roles (code, name, description, is_system, is_active)
		VALUES ($1, $2, NULLIF($3, ''), FALSE, TRUE)
		RETURNING id::text, code, name, description, is_system, is_active
	`, strings.ToUpper(strings.TrimSpace(input.Code)), strings.TrimSpace(input.Name), desc).
		Scan(&created.ID, &created.Code, &created.Name, &created.Description, &created.IsSystem, &created.IsActive)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return RoleWithPermissions{}, ErrRoleDuplicateCode
		}
		return RoleWithPermissions{}, fmt.Errorf("gagal menyimpan role baru: %w", err)
	}

	if err := insertRolePermissionsTx(qCtx, tx, created.ID, input.PermissionIDs); err != nil {
		return RoleWithPermissions{}, err
	}

	perms, err := loadRolePermCodesTx(qCtx, tx, created.ID)
	if err != nil {
		return RoleWithPermissions{}, err
	}
	created.Permissions = perms

	if err := tx.Commit(qCtx); err != nil {
		return RoleWithPermissions{}, fmt.Errorf("gagal commit create role: %w", err)
	}
	return created, nil
}

// UpdateRole memperbarui nama, deskripsi, atau status aktif role (menolak menonaktifkan ADMIN).
func (r *AuthRepository) UpdateRole(ctx context.Context, id string, input UpdateRoleInput) (RoleWithPermissions, error) {
	if r.pool == nil {
		return RoleWithPermissions{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var code string
	var currentActive bool
	err := r.pool.QueryRow(qCtx, `SELECT code, is_active FROM roles WHERE id = $1::uuid`, id).Scan(&code, &currentActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RoleWithPermissions{}, ErrRoleNotFound
		}
		return RoleWithPermissions{}, fmt.Errorf("gagal membaca role: %w", err)
	}
	isActive := currentActive
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	if code == "ADMIN" && !isActive {
		return RoleWithPermissions{}, ErrCannotDeactivateAdmin
	}

	desc := ""
	if input.Description != nil {
		desc = strings.TrimSpace(*input.Description)
	}

	var updated RoleWithPermissions
	err = r.pool.QueryRow(qCtx, `
		UPDATE roles
		SET name = $2, description = NULLIF($3, ''), is_active = $4
		WHERE id = $1::uuid
		RETURNING id::text, code, name, description, is_system, is_active
	`, id, strings.TrimSpace(input.Name), desc, isActive).
		Scan(&updated.ID, &updated.Code, &updated.Name, &updated.Description, &updated.IsSystem, &updated.IsActive)
	if err != nil {
		return RoleWithPermissions{}, fmt.Errorf("gagal memperbarui role: %w", err)
	}
	return updated, nil
}

// ReplaceRolePermissions mengganti seluruh permission milik satu role secara atomik.
func (r *AuthRepository) ReplaceRolePermissions(ctx context.Context, roleID string, permissionIDs []string) ([]string, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return nil, fmt.Errorf("gagal memulai transaksi update role_permissions: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	var exists bool
	if err := tx.QueryRow(qCtx, `SELECT EXISTS(SELECT 1 FROM roles WHERE id = $1::uuid)`, roleID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrRoleNotFound
	}

	if _, err := tx.Exec(qCtx, `DELETE FROM role_permissions WHERE role_id = $1::uuid`, roleID); err != nil {
		return nil, fmt.Errorf("gagal menghapus role_permissions lama: %w", err)
	}
	if err := insertRolePermissionsTx(qCtx, tx, roleID, permissionIDs); err != nil {
		return nil, err
	}
	perms, err := loadRolePermCodesTx(qCtx, tx, roleID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(qCtx); err != nil {
		return nil, fmt.Errorf("gagal commit update role_permissions: %w", err)
	}
	return perms, nil
}

// DeleteRole menghapus role custom bila tidak dilindungi is_system dan tidak dipakai user_roles.
func (r *AuthRepository) DeleteRole(ctx context.Context, id string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var isSystem bool
	var userCount int64
	err := r.pool.QueryRow(qCtx, `
		SELECT ro.is_system,
		       COALESCE((SELECT COUNT(*) FROM user_roles ur WHERE ur.role_id = ro.id), 0)
		FROM roles ro
		WHERE ro.id = $1::uuid
	`, id).Scan(&isSystem, &userCount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRoleNotFound
		}
		return fmt.Errorf("gagal memeriksa role: %w", err)
	}
	if isSystem {
		return ErrSystemRoleProtected
	}
	if userCount > 0 {
		return ErrRoleInUse
	}

	if _, err := r.pool.Exec(qCtx, `DELETE FROM roles WHERE id = $1::uuid`, id); err != nil {
		return fmt.Errorf("gagal menghapus role: %w", err)
	}
	return nil
}

func insertRolePermissionsTx(ctx context.Context, tx pgx.Tx, roleID string, permissionIDs []string) error {
	for _, pid := range permissionIDs {
		pid = strings.TrimSpace(pid)
		if pid == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO role_permissions (role_id, permission_id)
			VALUES ($1::uuid, $2::uuid)
			ON CONFLICT DO NOTHING
		`, roleID, pid); err != nil {
			return fmt.Errorf("gagal menyisipkan permission %s: %w", pid, err)
		}
	}
	return nil
}

func loadRolePermCodesTx(ctx context.Context, tx pgx.Tx, roleID string) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.code
		FROM role_permissions rp
		INNER JOIN permissions p ON p.id = rp.permission_id
		WHERE rp.role_id = $1::uuid
		ORDER BY p.code ASC
	`, roleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	perms := make([]string, 0)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		perms = append(perms, code)
	}
	return perms, rows.Err()
}
