package postgres

import (
	"context"
	"errors"
	"strings"
)

// LookupTeacher adalah item ringan dropdown daftar guru/GTK lintas role.
type LookupTeacher struct {
	ID       string  `json:"id"`
	UserID   string  `json:"userId"`
	FullName string  `json:"fullName"`
	NIP      *string `json:"nip,omitempty"`
}

// LookupStudent adalah item ringan autocomplete siswa lintas role tanpa data sensitif alamat/kontak.
type LookupStudent struct {
	ID        string  `json:"id"`
	NIS       string  `json:"nis"`
	FullName  string  `json:"fullName"`
	ClassID   *string `json:"classId,omitempty"`
	ClassName *string `json:"className,omitempty"`
}

// ListTeachersLookup mengambil daftar ringkas GTK aktif untuk dropdown pengawas/wali kelas/pembina.
func (r *Repository) ListTeachersLookup(ctx context.Context, search string) ([]LookupTeacher, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT sp.id::text, sp.user_id::text, u.full_name, sp.nip
		FROM staff_profiles sp
		JOIN users u ON u.id = sp.user_id
		WHERE u.is_active = TRUE
		  AND ($1 = '' OR u.full_name ILIKE '%' || $1 || '%' OR COALESCE(sp.nip, '') ILIKE '%' || $1 || '%')
		ORDER BY u.full_name ASC
		LIMIT 200
	`, strings.TrimSpace(search))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]LookupTeacher, 0)
	for rows.Next() {
		var it LookupTeacher
		if err := rows.Scan(&it.ID, &it.UserID, &it.FullName, &it.NIP); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ListStudentsLookup mengambil daftar ringkas siswa aktif untuk autocomplete lintas role.
func (r *Repository) ListStudentsLookup(ctx context.Context, search, classID string) ([]LookupStudent, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT sp.id::text, sp.nis, u.full_name, sp.current_class_id::text, c.name
		FROM student_profiles sp
		JOIN users u ON u.id = sp.user_id
		LEFT JOIN classes c ON c.id = sp.current_class_id
		WHERE sp.status = 'ACTIVE'
		  AND ($1 = '' OR u.full_name ILIKE '%' || $1 || '%' OR sp.nis ILIKE '%' || $1 || '%')
		  AND ($2 = '' OR sp.current_class_id = $2::uuid)
		ORDER BY u.full_name ASC
		LIMIT 100
	`, strings.TrimSpace(search), strings.TrimSpace(classID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]LookupStudent, 0)
	for rows.Next() {
		var it LookupStudent
		if err := rows.Scan(&it.ID, &it.NIS, &it.FullName, &it.ClassID, &it.ClassName); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}
