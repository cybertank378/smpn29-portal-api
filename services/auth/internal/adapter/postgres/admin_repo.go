package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

// ListUsers memuat daftar user dengan pagination dan pencarian opsional.
func (r *AuthRepository) ListUsers(ctx context.Context, search string, p domain.Pagination) ([]domain.User, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*)
		FROM users
		WHERE ($1 = '' OR username ILIKE '%' || $1 || '%' OR email ILIKE '%' || $1 || '%' OR full_name ILIKE '%' || $1 || '%')
	`, search).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung pengguna: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, COALESCE(sso_sub, ''), username, email, full_name, is_active, created_at, updated_at
		FROM users
		WHERE ($1 = '' OR username ILIKE '%' || $1 || '%' OR email ILIKE '%' || $1 || '%' OR full_name ILIKE '%' || $1 || '%')
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, search, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat daftar pengguna: %w", err)
	}
	defer rows.Close()

	users := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.SSOSub, &u.Username, &u.Email, &u.FullName, &u.IsActive, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris pengguna: %w", err)
		}
		users = append(users, u)
	}
	return users, total, rows.Err()
}

// GetUserDetail memuat profil user beserta seluruh penetapan user_roles.
func (r *AuthRepository) GetUserDetail(ctx context.Context, userID string) (domain.UserDetail, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var detail domain.UserDetail
	err := r.pool.QueryRow(qCtx, `
		SELECT id::text, COALESCE(sso_sub, ''), username, email, full_name, is_active, created_at, updated_at
		FROM users
		WHERE id = $1::uuid
	`, userID).Scan(
		&detail.ID, &detail.SSOSub, &detail.Username, &detail.Email, &detail.FullName,
		&detail.IsActive, &detail.CreatedAt, &detail.UpdatedAt,
	)
	if err != nil {
		return domain.UserDetail{}, fmt.Errorf("gagal memuat detail pengguna: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT ur.id::text, ur.user_id::text, ur.role_id::text, ro.code, ur.scope_class_id::text, ur.assigned_at
		FROM user_roles ur
		INNER JOIN roles ro ON ro.id = ur.role_id
		WHERE ur.user_id = $1::uuid
		ORDER BY ro.code ASC
	`, userID)
	if err != nil {
		return domain.UserDetail{}, fmt.Errorf("gagal memuat penetapan role: %w", err)
	}
	defer rows.Close()

	detail.Assignments = make([]domain.UserRole, 0)
	for rows.Next() {
		var a domain.UserRole
		if err := rows.Scan(&a.ID, &a.UserID, &a.RoleID, &a.RoleCode, &a.ScopeClassID, &a.AssignedAt); err != nil {
			return domain.UserDetail{}, fmt.Errorf("gagal membaca baris user_role: %w", err)
		}
		detail.Assignments = append(detail.Assignments, a)
	}
	return detail, rows.Err()
}

// UpdateUserStatus mengubah status aktif/nonaktif pengguna dan mengembalikan snapshot lama & baru.
func (r *AuthRepository) UpdateUserStatus(ctx context.Context, userID string, isActive bool) (domain.User, domain.User, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var oldUser domain.User
	err := r.pool.QueryRow(qCtx, `
		SELECT id::text, COALESCE(sso_sub, ''), username, email, full_name, is_active, created_at, updated_at
		FROM users
		WHERE id = $1::uuid
	`, userID).Scan(
		&oldUser.ID, &oldUser.SSOSub, &oldUser.Username, &oldUser.Email, &oldUser.FullName,
		&oldUser.IsActive, &oldUser.CreatedAt, &oldUser.UpdatedAt,
	)
	if err != nil {
		return domain.User{}, domain.User{}, fmt.Errorf("pengguna tidak ditemukan: %w", err)
	}

	var newUser domain.User
	err = r.pool.QueryRow(qCtx, `
		UPDATE users
		SET is_active = $2, updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING id::text, COALESCE(sso_sub, ''), username, email, full_name, is_active, created_at, updated_at
	`, userID, isActive).Scan(
		&newUser.ID, &newUser.SSOSub, &newUser.Username, &newUser.Email, &newUser.FullName,
		&newUser.IsActive, &newUser.CreatedAt, &newUser.UpdatedAt,
	)
	if err != nil {
		return domain.User{}, domain.User{}, fmt.Errorf("gagal memperbarui status pengguna: %w", err)
	}
	return oldUser, newUser, nil
}

// ListRoles memuat daftar seluruh 14 role resmi sekolah.
func (r *AuthRepository) ListRoles(ctx context.Context) ([]domain.Role, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, code, name, COALESCE(description, '')
		FROM roles
		ORDER BY code ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar role: %w", err)
	}
	defer rows.Close()

	roles := make([]domain.Role, 0)
	for rows.Next() {
		var ro domain.Role
		if err := rows.Scan(&ro.ID, &ro.Code, &ro.Name, &ro.Description); err != nil {
			return nil, fmt.Errorf("gagal membaca baris role: %w", err)
		}
		roles = append(roles, ro)
	}
	return roles, rows.Err()
}

// AssignUserRole menambahkan penetapan role + scope_class_id ke pengguna.
func (r *AuthRepository) AssignUserRole(ctx context.Context, userID, roleID string, scopeClassID *string) (domain.UserRole, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var scope string
	if scopeClassID != nil {
		scope = *scopeClassID
	}

	var ur domain.UserRole
	err := r.pool.QueryRow(qCtx, `
		WITH inserted AS (
			INSERT INTO user_roles (user_id, role_id, scope_class_id)
			VALUES ($1::uuid, $2::uuid, NULLIF($3, '')::uuid)
			RETURNING id, user_id, role_id, scope_class_id, assigned_at
		)
		SELECT i.id::text, i.user_id::text, i.role_id::text, ro.code, i.scope_class_id::text, i.assigned_at
		FROM inserted i
		INNER JOIN roles ro ON ro.id = i.role_id
	`, userID, roleID, scope).Scan(&ur.ID, &ur.UserID, &ur.RoleID, &ur.RoleCode, &ur.ScopeClassID, &ur.AssignedAt)
	if err != nil {
		return domain.UserRole{}, fmt.Errorf("gagal menetapkan role ke pengguna: %w", err)
	}
	return ur, nil
}

// RevokeUserRole mencabut satu penetapan user_roles dan mengembalikan snapshot lama.
func (r *AuthRepository) RevokeUserRole(ctx context.Context, assignmentID string) (domain.UserRole, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var ur domain.UserRole
	err := r.pool.QueryRow(qCtx, `
		SELECT ur.id::text, ur.user_id::text, ur.role_id::text, ro.code, ur.scope_class_id::text, ur.assigned_at
		FROM user_roles ur
		INNER JOIN roles ro ON ro.id = ur.role_id
		WHERE ur.id = $1::uuid
	`, assignmentID).Scan(&ur.ID, &ur.UserID, &ur.RoleID, &ur.RoleCode, &ur.ScopeClassID, &ur.AssignedAt)
	if err != nil {
		return domain.UserRole{}, fmt.Errorf("penetapan role tidak ditemukan: %w", err)
	}

	if _, err := r.pool.Exec(qCtx, `DELETE FROM user_roles WHERE id = $1::uuid`, assignmentID); err != nil {
		return domain.UserRole{}, fmt.Errorf("gagal mencabut role pengguna: %w", err)
	}
	return ur, nil
}

// ListParentLinks memuat relasi orang tua-anak terpaginasi.
func (r *AuthRepository) ListParentLinks(ctx context.Context, parentUserID string, p domain.Pagination) ([]domain.ParentStudentLink, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*)
		FROM parent_student_links
		WHERE ($1 = '' OR parent_user_id = $1::uuid)
	`, parentUserID).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung relasi orang tua-anak: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, parent_user_id::text, student_profile_id::text, relationship, is_primary, created_at
		FROM parent_student_links
		WHERE ($1 = '' OR parent_user_id = $1::uuid)
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, parentUserID, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat relasi orang tua-anak: %w", err)
	}
	defer rows.Close()

	links := make([]domain.ParentStudentLink, 0)
	for rows.Next() {
		var l domain.ParentStudentLink
		if err := rows.Scan(&l.ID, &l.ParentUserID, &l.StudentProfileID, &l.Relationship, &l.IsPrimary, &l.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris relasi orang tua-anak: %w", err)
		}
		links = append(links, l)
	}
	return links, total, rows.Err()
}

// CreateParentLink menambahkan relasi orang tua-anak baru.
func (r *AuthRepository) CreateParentLink(ctx context.Context, link domain.ParentStudentLink) (domain.ParentStudentLink, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var out domain.ParentStudentLink
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO parent_student_links (parent_user_id, student_profile_id, relationship, is_primary)
		VALUES ($1::uuid, $2::uuid, $3, $4)
		RETURNING id::text, parent_user_id::text, student_profile_id::text, relationship, is_primary, created_at
	`, link.ParentUserID, link.StudentProfileID, link.Relationship, link.IsPrimary).Scan(
		&out.ID, &out.ParentUserID, &out.StudentProfileID, &out.Relationship, &out.IsPrimary, &out.CreatedAt,
	)
	if err != nil {
		return domain.ParentStudentLink{}, fmt.Errorf("gagal menyimpan relasi orang tua-anak: %w", err)
	}
	return out, nil
}

// DeleteParentLink menghapus relasi orang tua-anak dan mengembalikan snapshot lama.
func (r *AuthRepository) DeleteParentLink(ctx context.Context, linkID string) (domain.ParentStudentLink, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var out domain.ParentStudentLink
	err := r.pool.QueryRow(qCtx, `
		DELETE FROM parent_student_links
		WHERE id = $1::uuid
		RETURNING id::text, parent_user_id::text, student_profile_id::text, relationship, is_primary, created_at
	`, linkID).Scan(
		&out.ID, &out.ParentUserID, &out.StudentProfileID, &out.Relationship, &out.IsPrimary, &out.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ParentStudentLink{}, fmt.Errorf("relasi orang tua-anak tidak ditemukan: %w", err)
		}
		return domain.ParentStudentLink{}, fmt.Errorf("gagal menghapus relasi orang tua-anak: %w", err)
	}
	return out, nil
}

// ListAuditLogs memuat daftar log audit dengan pagination dan filter (action, user_id, tanggal).
func (r *AuthRepository) ListAuditLogs(ctx context.Context, filter domain.AuditLogFilter, p domain.Pagination) ([]domain.AuditLog, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*)
		FROM audit_logs
		WHERE ($1 = '' OR action = $1)
		  AND ($2 = '' OR actor_id = $2::uuid)
		  AND ($3 = '' OR created_at >= $3::timestamptz)
		  AND ($4 = '' OR created_at <= $4::timestamptz)
	`, filter.Action, filter.UserID, filter.DateFrom, filter.DateTo).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung log audit: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT id, actor_id::text, action, entity_type, entity_id, host(ip_address), user_agent, metadata::text, created_at
		FROM audit_logs
		WHERE ($1 = '' OR action = $1)
		  AND ($2 = '' OR actor_id = $2::uuid)
		  AND ($3 = '' OR created_at >= $3::timestamptz)
		  AND ($4 = '' OR created_at <= $4::timestamptz)
		ORDER BY created_at DESC
		LIMIT $5 OFFSET $6
	`, filter.Action, filter.UserID, filter.DateFrom, filter.DateTo, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat log audit: %w", err)
	}
	defer rows.Close()

	logs := make([]domain.AuditLog, 0)
	for rows.Next() {
		var al domain.AuditLog
		var metaRaw string
		if err := rows.Scan(&al.ID, &al.ActorID, &al.Action, &al.EntityType, &al.EntityID, &al.IPAddress, &al.UserAgent, &metaRaw, &al.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris log audit: %w", err)
		}
		if metaRaw != "" {
			if unmarshalErr := json.Unmarshal([]byte(metaRaw), &al.Metadata); unmarshalErr != nil {
				al.Metadata = map[string]any{"raw": metaRaw}
			}
		}
		logs = append(logs, al)
	}
	return logs, total, rows.Err()
}
