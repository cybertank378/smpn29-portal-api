package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

var (
	ErrStudentDuplicate       = errors.New("data siswa (userId/nis/nisn) sudah terdaftar")
	ErrStaffDuplicate         = errors.New("data GTK (userId/nip/nuptk) sudah terdaftar")
	ErrStudentProfileNotFound = errors.New("profil siswa tidak ditemukan")
)

// CreateStudentInput adalah payload tambah 1 data induk siswa baru.
type CreateStudentInput struct {
	UserID         string  `json:"userId"`
	NIS            string  `json:"nis"`
	NISN           *string `json:"nisn,omitempty"`
	Gender         string  `json:"gender"`
	CurrentClassID *string `json:"currentClassId,omitempty"`
	EnrollmentYear *int    `json:"enrollmentYear,omitempty"`
}

// CreateStaffInput adalah payload tambah 1 data kepegawaian GTK baru.
type CreateStaffInput struct {
	UserID           string  `json:"userId"`
	NIP              *string `json:"nip,omitempty"`
	NUPTK            *string `json:"nuptk,omitempty"`
	EmploymentStatus string  `json:"employmentStatus"`
	PositionTitle    *string `json:"positionTitle,omitempty"`
	Phone            *string `json:"phone,omitempty"`
}

// StudentMutation merepresentasikan satu catatan mutasi siswa (IN/OUT/GRADUATED/DROPOUT).
type StudentMutation struct {
	ID                        string  `json:"id"`
	StudentProfileID          string  `json:"studentProfileId"`
	StudentName               *string `json:"studentName,omitempty"`
	MutationType              string  `json:"mutationType"`
	MutationDate              string  `json:"mutationDate"`
	OriginOrDestinationSchool *string `json:"originOrDestinationSchool,omitempty"`
	Reason                    *string `json:"reason,omitempty"`
	LetterID                  *string `json:"letterId,omitempty"`
	RecordedBy                *string `json:"recordedBy,omitempty"`
	NewStudentStatus          *string `json:"newStudentStatus,omitempty"`
}

func nullableStr(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// CreateStudent menyimpan 1 data induk siswa baru.
func (r *Repository) CreateStudent(ctx context.Context, in CreateStudentInput) (domain.StudentRecord, error) {
	if r.pool == nil {
		return domain.StudentRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var rec domain.StudentRecord
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO student_profiles (user_id, nis, nisn, gender, current_class_id, enrollment_year, status)
		VALUES ($1::uuid, $2, NULLIF($3, ''), $4, NULLIF($5, '')::uuid, $6, 'ACTIVE')
		RETURNING id::text, nis, nisn, gender, status
	`, in.UserID, in.NIS, nullableStr(in.NISN), in.Gender, nullableStr(in.CurrentClassID), in.EnrollmentYear).Scan(
		&rec.ID, &rec.NIS, &rec.NISN, &rec.Gender, &rec.Status,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.StudentRecord{}, ErrStudentDuplicate
		}
		return domain.StudentRecord{}, fmt.Errorf("gagal menyimpan data siswa: %w", err)
	}
	return rec, nil
}

// CreateStaff menyimpan 1 data kepegawaian GTK baru.
func (r *Repository) CreateStaff(ctx context.Context, in CreateStaffInput) (domain.StaffRecord, error) {
	if r.pool == nil {
		return domain.StaffRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var rec domain.StaffRecord
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO staff_profiles (user_id, nip, nuptk, employment_status, position_title, phone)
		VALUES ($1::uuid, NULLIF($2, ''), NULLIF($3, ''), $4, NULLIF($5, ''), NULLIF($6, ''))
		RETURNING id::text, nip, nuptk, employment_status, position_title
	`, in.UserID, nullableStr(in.NIP), nullableStr(in.NUPTK), in.EmploymentStatus, nullableStr(in.PositionTitle), nullableStr(in.Phone)).Scan(
		&rec.ID, &rec.NIP, &rec.NUPTK, &rec.EmploymentStatus, &rec.PositionTitle,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.StaffRecord{}, ErrStaffDuplicate
		}
		return domain.StaffRecord{}, fmt.Errorf("gagal menyimpan data GTK: %w", err)
	}
	return rec, nil
}

// ListStudentMutations memuat riwayat mutasi siswa berpaginasi.
func (r *Repository) ListStudentMutations(ctx context.Context, mutationType string, year int, p domain.Pagination) ([]StudentMutation, int, error) {
	if r.pool == nil {
		return nil, 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var total int
	if err := r.pool.QueryRow(qCtx, `
		SELECT COUNT(*)
		FROM student_mutations
		WHERE ($1 = '' OR mutation_type = $1)
		  AND ($2 = 0 OR EXTRACT(YEAR FROM mutation_date)::int = $2)
	`, strings.ToUpper(strings.TrimSpace(mutationType)), year).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("gagal menghitung riwayat mutasi siswa: %w", err)
	}

	rows, err := r.pool.Query(qCtx, `
		SELECT sm.id::text, sm.student_profile_id::text, u.full_name,
		       sm.mutation_type, sm.mutation_date::text, sm.origin_or_destination_school,
		       sm.reason, sm.letter_id::text, sm.recorded_by::text
		FROM student_mutations sm
		INNER JOIN student_profiles sp ON sp.id = sm.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		WHERE ($1 = '' OR sm.mutation_type = $1)
		  AND ($2 = 0 OR EXTRACT(YEAR FROM sm.mutation_date)::int = $2)
		ORDER BY sm.mutation_date DESC, sm.created_at DESC
		LIMIT $3 OFFSET $4
	`, strings.ToUpper(strings.TrimSpace(mutationType)), year, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("gagal memuat riwayat mutasi siswa: %w", err)
	}
	defer rows.Close()

	items := make([]StudentMutation, 0)
	for rows.Next() {
		var m StudentMutation
		if scanErr := rows.Scan(
			&m.ID, &m.StudentProfileID, &m.StudentName,
			&m.MutationType, &m.MutationDate, &m.OriginOrDestinationSchool,
			&m.Reason, &m.LetterID, &m.RecordedBy,
		); scanErr != nil {
			return nil, 0, fmt.Errorf("gagal memindai riwayat mutasi siswa: %w", scanErr)
		}
		items = append(items, m)
	}
	return items, total, rows.Err()
}

// CreateStudentMutation mencatat mutasi siswa dan memperbarui student_profiles.status dalam 1 transaksi DB.
func (r *Repository) CreateStudentMutation(ctx context.Context, recordedBy string, in StudentMutation) (StudentMutation, error) {
	if r.pool == nil {
		return StudentMutation{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	newStatus := "INACTIVE"
	switch in.MutationType {
	case "IN":
		newStatus = "ACTIVE"
	case "OUT":
		newStatus = "TRANSFERRED"
	case "GRADUATED":
		newStatus = "GRADUATED"
	case "DROPOUT":
		newStatus = "INACTIVE"
	}

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return StudentMutation{}, fmt.Errorf("gagal memulai transaksi mutasi siswa: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	tag, err := tx.Exec(qCtx, `
		UPDATE student_profiles
		SET status = $1, updated_at = NOW()
		WHERE id = $2::uuid
	`, newStatus, in.StudentProfileID)
	if err != nil {
		return StudentMutation{}, fmt.Errorf("gagal memperbarui status siswa: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return StudentMutation{}, ErrStudentProfileNotFound
	}

	in.RecordedBy = &recordedBy
	in.NewStudentStatus = &newStatus
	err = tx.QueryRow(qCtx, `
		INSERT INTO student_mutations (student_profile_id, mutation_type, mutation_date, origin_or_destination_school, reason, letter_id, recorded_by)
		VALUES ($1::uuid, $2, $3::date, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, '')::uuid, $7::uuid)
		RETURNING id::text
	`, in.StudentProfileID, in.MutationType, in.MutationDate,
		nullableStr(in.OriginOrDestinationSchool), nullableStr(in.Reason), nullableStr(in.LetterID), recordedBy,
	).Scan(&in.ID)
	if err != nil {
		return StudentMutation{}, fmt.Errorf("gagal menyimpan log mutasi siswa: %w", err)
	}

	if err := tx.Commit(qCtx); err != nil {
		return StudentMutation{}, fmt.Errorf("gagal commit transaksi mutasi siswa: %w", err)
	}
	return in, nil
}
