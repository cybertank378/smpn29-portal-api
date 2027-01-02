package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

const MaxBatchAttendanceItems = 60

var (
	ErrTeachingDocNotFound = errors.New("perangkat ajar tidak ditemukan")
	ErrTeachingDocApproved = errors.New("perangkat ajar yang sudah disetujui tidak dapat diubah atau dihapus")
)

// TeacherTeachingDoc merepresentasikan perangkat ajar milik guru beserta status verifikasinya.
type TeacherTeachingDoc struct {
	ID           string  `json:"id"`
	TeacherID    string  `json:"teacherId"`
	SubjectID    string  `json:"subjectId"`
	GradeLevel   int     `json:"gradeLevel"`
	AcademicYear string  `json:"academicYear"`
	Semester     int     `json:"semester"`
	DocType      string  `json:"docType"`
	Title        string  `json:"title"`
	FileKey      string  `json:"fileKey"`
	Status       string  `json:"status"`
	ReviewedAt   *string `json:"reviewedAt,omitempty"`
}

// ClassAttendanceEntry merepresentasikan satu baris presensi siswa pada kelas & tanggal tertentu.
type ClassAttendanceEntry struct {
	StudentProfileID string  `json:"studentProfileId"`
	NIS              string  `json:"nis"`
	FullName         string  `json:"fullName"`
	Date             string  `json:"date"`
	Status           string  `json:"status"`
	Notes            *string `json:"notes,omitempty"`
	Source           string  `json:"source"`
}

// BatchAttendanceItem adalah satu item input presensi batch kelas.
type BatchAttendanceItem struct {
	StudentProfileID string  `json:"studentProfileId"`
	Status           string  `json:"status"`
	Notes            *string `json:"notes,omitempty"`
}

// ListTeacherTeachingDocuments memuat perangkat ajar milik guru sendiri dengan filter opsional.
func (r *Repository) ListTeacherTeachingDocuments(ctx context.Context, teacherID, status, academicYear string, semester int) ([]TeacherTeachingDoc, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, teacher_id::text, subject_id::text, grade_level, academic_year, semester,
		       doc_type, title, file_key, status, reviewed_at::text
		FROM teaching_documents
		WHERE teacher_id = $1::uuid
		  AND ($2 = '' OR status = $2)
		  AND ($3 = '' OR academic_year = $3)
		  AND ($4 = 0 OR semester = $4)
		ORDER BY updated_at DESC, created_at DESC
	`, teacherID, strings.ToUpper(strings.TrimSpace(status)), strings.TrimSpace(academicYear), semester)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat perangkat ajar guru: %w", err)
	}
	defer rows.Close()

	items := make([]TeacherTeachingDoc, 0)
	for rows.Next() {
		var d TeacherTeachingDoc
		if scanErr := rows.Scan(&d.ID, &d.TeacherID, &d.SubjectID, &d.GradeLevel, &d.AcademicYear, &d.Semester,
			&d.DocType, &d.Title, &d.FileKey, &d.Status, &d.ReviewedAt); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai perangkat ajar guru: %w", scanErr)
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

// UpdateTeacherTeachingDocument merevisi perangkat ajar milik guru (ditolak jika sudah APPROVED; reset ke SUBMITTED bila REJECTED).
func (r *Repository) UpdateTeacherTeachingDocument(ctx context.Context, id, teacherID, title, docType, fileKey string) (string, error) {
	if r.pool == nil {
		return "", errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var currentStatus string
	err := r.pool.QueryRow(qCtx, `
		SELECT status FROM teaching_documents
		WHERE id = $1::uuid AND teacher_id = $2::uuid
	`, id, teacherID).Scan(&currentStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrTeachingDocNotFound
		}
		return "", fmt.Errorf("gagal memeriksa perangkat ajar: %w", err)
	}
	if currentStatus == "APPROVED" {
		return "", ErrTeachingDocApproved
	}

	newStatus := currentStatus
	if currentStatus == "REJECTED" {
		newStatus = "SUBMITTED"
	}

	_, err = r.pool.Exec(qCtx, `
		UPDATE teaching_documents
		SET title = COALESCE(NULLIF($1, ''), title),
		    doc_type = COALESCE(NULLIF($2, ''), doc_type),
		    file_key = COALESCE(NULLIF($3, ''), file_key),
		    status = $4,
		    updated_at = NOW()
		WHERE id = $5::uuid AND teacher_id = $6::uuid
	`, strings.TrimSpace(title), strings.ToUpper(strings.TrimSpace(docType)), strings.TrimSpace(fileKey), newStatus, id, teacherID)
	if err != nil {
		return "", fmt.Errorf("gagal memperbarui perangkat ajar: %w", err)
	}
	return newStatus, nil
}

// DeleteTeacherTeachingDocument menghapus perangkat ajar milik guru jika belum APPROVED.
func (r *Repository) DeleteTeacherTeachingDocument(ctx context.Context, id, teacherID string) error {
	if r.pool == nil {
		return errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var currentStatus string
	err := r.pool.QueryRow(qCtx, `
		SELECT status FROM teaching_documents
		WHERE id = $1::uuid AND teacher_id = $2::uuid
	`, id, teacherID).Scan(&currentStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTeachingDocNotFound
		}
		return fmt.Errorf("gagal memeriksa perangkat ajar: %w", err)
	}
	if currentStatus == "APPROVED" {
		return ErrTeachingDocApproved
	}

	_, err = r.pool.Exec(qCtx, `
		DELETE FROM teaching_documents
		WHERE id = $1::uuid AND teacher_id = $2::uuid
	`, id, teacherID)
	if err != nil {
		return fmt.Errorf("gagal menghapus perangkat ajar: %w", err)
	}
	return nil
}

// ListClassAttendances memuat riwayat presensi siswa pada kelas dan tanggal tertentu.
func (r *Repository) ListClassAttendances(ctx context.Context, classID, date string) ([]ClassAttendanceEntry, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT a.student_profile_id::text, sp.nis, u.full_name, a.date::text, a.status, a.notes, a.source
		FROM attendances a
		INNER JOIN student_profiles sp ON sp.id = a.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		WHERE sp.current_class_id = $1::uuid AND a.date = $2::date
		ORDER BY u.full_name ASC
	`, classID, date)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat presensi kelas: %w", err)
	}
	defer rows.Close()

	items := make([]ClassAttendanceEntry, 0)
	for rows.Next() {
		var e ClassAttendanceEntry
		if scanErr := rows.Scan(&e.StudentProfileID, &e.NIS, &e.FullName, &e.Date, &e.Status, &e.Notes, &e.Source); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai presensi kelas: %w", scanErr)
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

// UpsertClassAttendancesBatch menyimpan/memperbarui presensi satu kelas sekaligus dalam 1 transaksi database.
func (r *Repository) UpsertClassAttendancesBatch(ctx context.Context, classID, date, recordedBy string, items []BatchAttendanceItem) (int, error) {
	if r.pool == nil {
		return 0, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	tx, err := r.pool.Begin(qCtx)
	if err != nil {
		return 0, fmt.Errorf("gagal memulai transaksi presensi batch: %w", err)
	}
	defer func() { _ = tx.Rollback(qCtx) }()

	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO attendances (student_profile_id, class_id, date, status, notes, recorded_by, source)
			VALUES ($1::uuid, $2::uuid, $3::date, $4, $5, $6::uuid, 'MANUAL')
			ON CONFLICT (student_profile_id, date) DO UPDATE SET
				status = EXCLUDED.status,
				notes = EXCLUDED.notes,
				recorded_by = EXCLUDED.recorded_by,
				class_id = EXCLUDED.class_id,
				updated_at = NOW()
		`, it.StudentProfileID, classID, date, strings.ToUpper(strings.TrimSpace(it.Status)), it.Notes, recordedBy)
	}
	res := tx.SendBatch(qCtx, batch)
	for range items {
		if _, execErr := res.Exec(); execErr != nil {
			_ = res.Close()
			return 0, fmt.Errorf("gagal menyimpan salah satu baris presensi batch: %w", execErr)
		}
	}
	if err := res.Close(); err != nil {
		return 0, fmt.Errorf("gagal menutup batch presensi: %w", err)
	}
	if err := tx.Commit(qCtx); err != nil {
		return 0, fmt.Errorf("gagal commit transaksi presensi batch: %w", err)
	}
	return len(items), nil
}
