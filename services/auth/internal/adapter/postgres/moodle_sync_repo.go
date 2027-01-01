package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

// GetMoodleUserByIdentifier mencari profil pengguna + kelas/cohort berdasarkan username, email, atau sso_sub.
func (r *AuthRepository) GetMoodleUserByIdentifier(ctx context.Context, identifier string) (domain.MoodleUserProfile, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var p domain.MoodleUserProfile
	var idNumber, classID, className, academicYear string
	var gradeLevel int
	var rolesRaw string

	err := r.pool.QueryRow(qCtx, `
		SELECT
			u.id::text,
			u.username,
			u.email,
			u.full_name,
			u.is_active,
			COALESCE(NULLIF(sp.nisn, ''), sp.nis, st.nip, ''),
			COALESCE(c.id::text, ''),
			COALESCE(c.name, ''),
			COALESCE(c.grade_level, 0),
			COALESCE(c.academic_year, ''),
			COALESCE((
				SELECT STRING_AGG(DISTINCT ro.code, ',')
				FROM user_roles ur
				INNER JOIN roles ro ON ro.id = ur.role_id
				WHERE ur.user_id = u.id
			), '')
		FROM users u
		LEFT JOIN student_profiles sp ON sp.user_id = u.id
		LEFT JOIN staff_profiles st ON st.user_id = u.id
		LEFT JOIN classes c ON c.id = sp.current_class_id
		WHERE u.username = $1 OR u.email = $1 OR u.sso_sub = $1
		LIMIT 1
	`, identifier).Scan(
		&p.ID, &p.Username, &p.Email, &p.FullName, &p.IsActive,
		&idNumber, &classID, &className, &gradeLevel, &academicYear, &rolesRaw,
	)
	if err != nil {
		return domain.MoodleUserProfile{}, fmt.Errorf("pengguna untuk Moodle tidak ditemukan: %w", err)
	}

	hydrateMoodleProfile(&p, idNumber, classID, className, gradeLevel, academicYear, rolesRaw)
	return p, nil
}

// ListMoodleUsers memuat daftar pengguna + kelas/cohort terpaginasi untuk sinkronisasi LMS/CBT Moodle.
func (r *AuthRepository) ListMoodleUsers(ctx context.Context, classID, roleCode string, pg domain.Pagination) ([]domain.MoodleUserProfile, int, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(DISTINCT u.id)
		FROM users u
		LEFT JOIN student_profiles sp ON sp.user_id = u.id
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN roles ro ON ro.id = ur.role_id
		WHERE u.is_active = TRUE
		  AND ($1 = '' OR sp.current_class_id = $1::uuid)
		  AND ($2 = '' OR ro.code = $2)
	`, classID, roleCode).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung daftar pengguna Moodle: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT
			u.id::text,
			u.username,
			u.email,
			u.full_name,
			u.is_active,
			COALESCE(NULLIF(sp.nisn, ''), sp.nis, st.nip, ''),
			COALESCE(c.id::text, ''),
			COALESCE(c.name, ''),
			COALESCE(c.grade_level, 0),
			COALESCE(c.academic_year, ''),
			COALESCE(STRING_AGG(DISTINCT ro.code, ','), '')
		FROM users u
		LEFT JOIN student_profiles sp ON sp.user_id = u.id
		LEFT JOIN staff_profiles st ON st.user_id = u.id
		LEFT JOIN classes c ON c.id = sp.current_class_id
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN roles ro ON ro.id = ur.role_id
		WHERE u.is_active = TRUE
		  AND ($1 = '' OR sp.current_class_id = $1::uuid)
		  AND ($2 = '' OR ro.code = $2)
		GROUP BY u.id, u.username, u.email, u.full_name, u.is_active, sp.nisn, sp.nis, st.nip, c.id, c.name, c.grade_level, c.academic_year
		ORDER BY u.username ASC
		LIMIT $3 OFFSET $4
	`, classID, roleCode, pg.Limit, pg.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat daftar pengguna Moodle: %w", err)
	}
	defer rows.Close()

	items := make([]domain.MoodleUserProfile, 0)
	for rows.Next() {
		var p domain.MoodleUserProfile
		var idNumber, cID, cName, acYear, rolesRaw string
		var grade int
		if err := rows.Scan(&p.ID, &p.Username, &p.Email, &p.FullName, &p.IsActive,
			&idNumber, &cID, &cName, &grade, &acYear, &rolesRaw); err != nil {
			return nil, 0, fmt.Errorf("gagal membaca baris pengguna Moodle: %w", err)
		}
		hydrateMoodleProfile(&p, idNumber, cID, cName, grade, acYear, rolesRaw)
		items = append(items, p)
	}
	return items, total, rows.Err()
}

func hydrateMoodleProfile(p *domain.MoodleUserProfile, idNumber, classID, className string, gradeLevel int, academicYear, rolesRaw string) {
	p.IDNumber = idNumber
	if rolesRaw != "" {
		p.Roles = strings.Split(rolesRaw, ",")
	} else {
		p.Roles = []string{}
	}
	p.MoodleRole = domain.MapPortalRoleToMoodle(p.Roles)
	if classID != "" {
		p.Class = &domain.MoodleClassInfo{
			ID:           classID,
			Name:         className,
			GradeLevel:   gradeLevel,
			AcademicYear: academicYear,
		}
		p.CohortIDNumber = domain.FormatCohortIDNumber(academicYear, className)
	}
}
