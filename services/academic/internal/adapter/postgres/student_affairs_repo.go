package postgres

import (
	"context"
	"fmt"
	"time"
)

// StudentAchievement merepresentasikan prestasi siswa (lomba + sertifikat R2).
type StudentAchievement struct {
	ID               string  `json:"id"`
	StudentProfileID string  `json:"studentProfileId"`
	Title            string  `json:"title"`
	Level            string  `json:"level"`
	RankLabel        string  `json:"rankLabel"`
	Organizer        *string `json:"organizer,omitempty"`
	EventDate        string  `json:"eventDate"`
	CertificateKey   *string `json:"certificateKey,omitempty"`
}

// ExtracurricularMember merepresentasikan anggota ekstrakurikuler/OSIS.
type ExtracurricularMember struct {
	ID               string `json:"id"`
	StudentProfileID string `json:"studentProfileId"`
	StudentName      string `json:"studentName"`
	AcademicYear     string `json:"academicYear"`
	MemberRole       string `json:"memberRole"`
}

// PPDBMPLSRecord merepresentasikan data daftar ulang PPDB atau peserta MPLS.
type PPDBMPLSRecord struct {
	ID           string  `json:"id"`
	FullName     string  `json:"fullName"`
	NISN         *string `json:"nisn,omitempty"`
	ProgramType  string  `json:"programType"` // PPDB | MPLS
	AcademicYear string  `json:"academicYear"`
	GroupName    *string `json:"groupName,omitempty"`
	Status       string  `json:"status"`
	Notes        *string `json:"notes,omitempty"`
}

// CounselingReferral merepresentasikan rujukan siswa dari Kesiswaan ke BK.
type CounselingReferral struct {
	ID               string    `json:"id"`
	StudentProfileID string    `json:"studentProfileId"`
	ReferredBy       string    `json:"referredBy"`
	Reason           string    `json:"reason"`
	Urgency          string    `json:"urgency"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"createdAt"`
}

func (r *Repository) UpdateDisciplinePoint(ctx context.Context, id, pointType, category string, points int, description string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE discipline_points
		SET point_type = $1, category = $2, points = $3, description = $4
		WHERE id = $5::uuid
	`, pointType, category, points, description, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui poin kedisiplinan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("poin kedisiplinan tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteDisciplinePoint(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM discipline_points WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus poin kedisiplinan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("poin kedisiplinan tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateExtracurricular(ctx context.Context, id, name string, schedule *string, isActive bool) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE extracurriculars
		SET name = $1, schedule = $2, is_active = $3, updated_at = NOW()
		WHERE id = $4::uuid
	`, name, schedule, isActive, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui ekstrakurikuler: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("ekstrakurikuler tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteExtracurricular(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM extracurriculars WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus ekstrakurikuler: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("ekstrakurikuler tidak ditemukan")
	}
	return nil
}

func (r *Repository) ListExtracurricularMembers(ctx context.Context, extraID string) ([]ExtracurricularMember, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := r.pool.Query(qCtx, `
		SELECT em.id::text, em.student_profile_id::text, u.full_name, em.academic_year, em.member_role
		FROM extracurricular_members em
		INNER JOIN student_profiles sp ON sp.id = em.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		WHERE em.extracurricular_id = $1::uuid
		ORDER BY u.full_name ASC
	`, extraID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat anggota ekstrakurikuler: %w", err)
	}
	defer rows.Close()

	items := make([]ExtracurricularMember, 0)
	for rows.Next() {
		var m ExtracurricularMember
		if err := rows.Scan(&m.ID, &m.StudentProfileID, &m.StudentName, &m.AcademicYear, &m.MemberRole); err != nil {
			return nil, fmt.Errorf("gagal membaca anggota ekstrakurikuler: %w", err)
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (r *Repository) RemoveExtracurricularMember(ctx context.Context, extraID, studentID string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		DELETE FROM extracurricular_members
		WHERE extracurricular_id = $1::uuid AND student_profile_id = $2::uuid
	`, extraID, studentID)
	if err != nil {
		return fmt.Errorf("gagal mengeluarkan anggota ekstrakurikuler: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("anggota ekstrakurikuler tidak ditemukan")
	}
	return nil
}

func (r *Repository) ReviewLeaveRequestAny(ctx context.Context, id, reviewerID, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE leave_requests
		SET status = $1, reviewed_by = $2::uuid, reviewed_at = NOW(), updated_at = NOW()
		WHERE id = $3::uuid
	`, status, reviewerID, id)
	if err != nil {
		return fmt.Errorf("gagal memvalidasi izin siswa: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("pengajuan izin tidak ditemukan")
	}
	return nil
}

func (r *Repository) ListAchievements(ctx context.Context, studentID string) ([]StudentAchievement, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, title, level, rank_label, organizer, event_date::text, certificate_key
		FROM student_achievements
		WHERE ($1 = '' OR student_profile_id = $1::uuid)
		ORDER BY event_date DESC, created_at DESC
		LIMIT 100
	`, studentID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat prestasi siswa: %w", err)
	}
	defer rows.Close()

	items := make([]StudentAchievement, 0)
	for rows.Next() {
		var a StudentAchievement
		if err := rows.Scan(&a.ID, &a.StudentProfileID, &a.Title, &a.Level, &a.RankLabel, &a.Organizer, &a.EventDate, &a.CertificateKey); err != nil {
			return nil, fmt.Errorf("gagal membaca baris prestasi: %w", err)
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (r *Repository) CreateAchievement(ctx context.Context, recordedBy string, a StudentAchievement) (StudentAchievement, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO student_achievements (student_profile_id, title, level, rank_label, organizer, event_date, certificate_key, recorded_by)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::date, $7, NULLIF($8, '')::uuid)
		RETURNING id::text
	`, a.StudentProfileID, a.Title, a.Level, a.RankLabel, a.Organizer, a.EventDate, a.CertificateKey, recordedBy).Scan(&a.ID)
	if err != nil {
		return StudentAchievement{}, fmt.Errorf("gagal menyimpan prestasi siswa: %w", err)
	}
	return a, nil
}

func (r *Repository) UpdateAchievement(ctx context.Context, id string, a StudentAchievement) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE student_achievements
		SET title = $1, level = $2, rank_label = $3, organizer = $4, event_date = $5::date, certificate_key = $6, updated_at = NOW()
		WHERE id = $7::uuid
	`, a.Title, a.Level, a.RankLabel, a.Organizer, a.EventDate, a.CertificateKey, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui prestasi siswa: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("prestasi siswa tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteAchievement(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM student_achievements WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus prestasi siswa: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("prestasi siswa tidak ditemukan")
	}
	return nil
}

func (r *Repository) ListPPDBMPLS(ctx context.Context, programType, academicYear string) ([]PPDBMPLSRecord, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, full_name, nisn, program_type, academic_year, group_name, status, notes
		FROM ppdb_mpls_records
		WHERE ($1 = '' OR program_type = $1)
		  AND ($2 = '' OR academic_year = $2)
		ORDER BY created_at DESC
		LIMIT 200
	`, programType, academicYear)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat data PPDB/MPLS: %w", err)
	}
	defer rows.Close()

	items := make([]PPDBMPLSRecord, 0)
	for rows.Next() {
		var rec PPDBMPLSRecord
		if err := rows.Scan(&rec.ID, &rec.FullName, &rec.NISN, &rec.ProgramType, &rec.AcademicYear, &rec.GroupName, &rec.Status, &rec.Notes); err != nil {
			return nil, fmt.Errorf("gagal membaca baris PPDB/MPLS: %w", err)
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (r *Repository) CreatePPDBMPLS(ctx context.Context, rec PPDBMPLSRecord) (PPDBMPLSRecord, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	if rec.Status == "" {
		rec.Status = "REGISTERED"
	}
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO ppdb_mpls_records (full_name, nisn, program_type, academic_year, group_name, status, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id::text
	`, rec.FullName, rec.NISN, rec.ProgramType, rec.AcademicYear, rec.GroupName, rec.Status, rec.Notes).Scan(&rec.ID)
	if err != nil {
		return PPDBMPLSRecord{}, fmt.Errorf("gagal menyimpan data PPDB/MPLS: %w", err)
	}
	return rec, nil
}

func (r *Repository) UpdatePPDBMPLSStatus(ctx context.Context, id, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE ppdb_mpls_records SET status = $1, updated_at = NOW() WHERE id = $2::uuid
	`, status, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui status PPDB/MPLS: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("data PPDB/MPLS tidak ditemukan")
	}
	return nil
}

func (r *Repository) CreateCounselingReferral(ctx context.Context, referredBy string, ref CounselingReferral) (CounselingReferral, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	if ref.Urgency == "" {
		ref.Urgency = "MEDIUM"
	}
	ref.ReferredBy = referredBy
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO counseling_referrals (student_profile_id, referred_by, reason, urgency)
		VALUES ($1::uuid, $2::uuid, $3, $4)
		RETURNING id::text, status, created_at
	`, ref.StudentProfileID, referredBy, ref.Reason, ref.Urgency).Scan(&ref.ID, &ref.Status, &ref.CreatedAt)
	if err != nil {
		return CounselingReferral{}, fmt.Errorf("gagal membuat rujukan ke BK: %w", err)
	}
	return ref, nil
}

func (r *Repository) ListCounselingReferrals(ctx context.Context, status string) ([]CounselingReferral, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, student_profile_id::text, referred_by::text, reason, urgency, status, created_at
		FROM counseling_referrals
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT 100
	`, status)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat rujukan BK: %w", err)
	}
	defer rows.Close()

	items := make([]CounselingReferral, 0)
	for rows.Next() {
		var ref CounselingReferral
		if err := rows.Scan(&ref.ID, &ref.StudentProfileID, &ref.ReferredBy, &ref.Reason, &ref.Urgency, &ref.Status, &ref.CreatedAt); err != nil {
			return nil, fmt.Errorf("gagal membaca rujukan BK: %w", err)
		}
		items = append(items, ref)
	}
	return items, rows.Err()
}
