package postgres

import (
	"context"
	"fmt"
	"time"
)

// LabUsageLog merepresentasikan catatan pemakaian laboratorium (LAB_STAFF).
type LabUsageLog struct {
	ID        string     `json:"id"`
	LabName   string     `json:"labName"`
	TeacherID *string    `json:"teacherId,omitempty"`
	ClassID   *string    `json:"classId,omitempty"`
	Purpose   string     `json:"purpose"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
	Notes     *string    `json:"notes,omitempty"`
}

func (r *Repository) CreateAsset(ctx context.Context, assetCode, name, category, location, condition string, notes *string) (string, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	var id string
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO assets (asset_code, name, category, location, condition, notes)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text
	`, assetCode, name, category, location, condition, notes).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("gagal menambahkan aset: %w", err)
	}
	return id, nil
}

func (r *Repository) UpdateAsset(ctx context.Context, id, name, location, condition string, notes *string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE assets SET name = $1, location = $2, condition = $3, notes = $4, updated_at = NOW() WHERE id = $5::uuid
	`, name, location, condition, notes, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui aset: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("aset tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteAsset(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM assets WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus aset: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("aset tidak ditemukan")
	}
	return nil
}

func (r *Repository) DecideRoomBooking(ctx context.Context, id, approverID, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE room_bookings SET status = $1, approved_by = NULLIF($2, '')::uuid, updated_at = NOW() WHERE id = $3::uuid
	`, status, approverID, id)
	if err != nil {
		return fmt.Errorf("gagal memvalidasi booking ruang: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("booking ruang tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateArticle(ctx context.Context, id, title string, excerpt *string, content, category, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE articles
		SET title = $1, excerpt = $2, content = $3, category = $4, status = $5,
		    published_at = CASE WHEN $5 = 'PUBLISHED' AND published_at IS NULL THEN NOW() ELSE published_at END,
		    updated_at = NOW()
		WHERE id = $6::uuid
	`, title, excerpt, content, category, status, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui artikel: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("artikel tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateBanner(ctx context.Context, id, title string, subtitle *string, displayOrder int, isActive bool) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE hero_banners SET title = $1, subtitle = $2, display_order = $3, is_active = $4, updated_at = NOW() WHERE id = $5::uuid
	`, title, subtitle, displayOrder, isActive, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui hero banner: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("banner tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateAnnouncement(ctx context.Context, id, title, content string, isPinned bool) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE announcements SET title = $1, content = $2, is_pinned = $3, updated_at = NOW() WHERE id = $4::uuid
	`, title, content, isPinned, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui pengumuman: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("pengumuman tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateStudent(ctx context.Context, id, status string, classID *string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	cID := ""
	if classID != nil {
		cID = *classID
	}
	tag, err := r.pool.Exec(qCtx, `
		UPDATE student_profiles SET status = $1, current_class_id = NULLIF($2, '')::uuid, updated_at = NOW() WHERE id = $3::uuid
	`, status, cID, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui data siswa: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("data siswa tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteStudent(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM student_profiles WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus data siswa: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("data siswa tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateStaff(ctx context.Context, id, employmentStatus string, positionTitle *string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE staff_profiles SET employment_status = $1, position_title = $2, updated_at = NOW() WHERE id = $3::uuid
	`, employmentStatus, positionTitle, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui data GTK: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("data GTK tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteStaff(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM staff_profiles WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus data GTK: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("data GTK tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateLetterStatus(ctx context.Context, id, status string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE letters
		SET status = $1, issued_at = CASE WHEN $1 = 'ISSUED' THEN NOW() ELSE issued_at END, updated_at = NOW()
		WHERE id = $2::uuid
	`, status, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui status surat: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("surat tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteLetter(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM letters WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus surat: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("surat tidak ditemukan")
	}
	return nil
}

func (r *Repository) UpdateBook(ctx context.Context, id, title string, author, category, shelfLocation *string, totalCopies int) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `
		UPDATE library_books
		SET title = $1, author = $2, category = $3, shelf_location = $4,
		    total_copies = $5, available_copies = LEAST($5, available_copies), updated_at = NOW()
		WHERE id = $6::uuid
	`, title, author, category, shelfLocation, totalCopies, id)
	if err != nil {
		return fmt.Errorf("gagal memperbarui buku: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("buku tidak ditemukan")
	}
	return nil
}

func (r *Repository) DeleteBook(ctx context.Context, id string) error {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	tag, err := r.pool.Exec(qCtx, `DELETE FROM library_books WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus buku: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("buku tidak ditemukan")
	}
	return nil
}

func (r *Repository) ListLabUsageLogs(ctx context.Context, labName string) ([]LabUsageLog, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := r.pool.Query(qCtx, `
		SELECT id::text, lab_name, teacher_id::text, class_id::text, purpose, started_at, ended_at, notes
		FROM lab_usage_logs
		WHERE ($1 = '' OR lab_name = $1)
		ORDER BY started_at DESC
		LIMIT 100
	`, labName)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat log penggunaan laboratorium: %w", err)
	}
	defer rows.Close()

	items := make([]LabUsageLog, 0)
	for rows.Next() {
		var l LabUsageLog
		if err := rows.Scan(&l.ID, &l.LabName, &l.TeacherID, &l.ClassID, &l.Purpose, &l.StartedAt, &l.EndedAt, &l.Notes); err != nil {
			return nil, fmt.Errorf("gagal membaca log laboratorium: %w", err)
		}
		items = append(items, l)
	}
	return items, rows.Err()
}

func (r *Repository) CreateLabUsageLog(ctx context.Context, l LabUsageLog) (LabUsageLog, error) {
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	err := r.pool.QueryRow(qCtx, `
		INSERT INTO lab_usage_logs (lab_name, teacher_id, class_id, purpose, notes)
		VALUES ($1, $2::uuid, $3::uuid, $4, $5)
		RETURNING id::text, started_at
	`, l.LabName, l.TeacherID, l.ClassID, l.Purpose, l.Notes).Scan(&l.ID, &l.StartedAt)
	if err != nil {
		return LabUsageLog{}, fmt.Errorf("gagal menyimpan log laboratorium: %w", err)
	}
	return l, nil
}
