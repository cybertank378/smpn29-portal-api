package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// TeacherExamGradeRecord merepresentasikan satu baris exam_grades beserta ID untuk koreksi guru.
type TeacherExamGradeRecord struct {
	ID string `json:"id"`
	ExamGradeRow
}

// TeacherTeachesClassSubject memverifikasi apakah guru memiliki jadwal mengajar pada classId + subjectId terkait.
func (r *Repository) TeacherTeachesClassSubject(ctx context.Context, teacherID, classID, subjectID string) (bool, error) {
	if r.pool == nil {
		return false, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var ok bool
	err := r.pool.QueryRow(qCtx, `
		SELECT EXISTS (
			SELECT 1 FROM schedules
			WHERE teacher_id = $1::uuid AND class_id = $2::uuid AND subject_id = $3::uuid
		)
	`, teacherID, classID, subjectID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("gagal memverifikasi penugasan mengajar guru: %w", err)
	}
	return ok, nil
}

// FindExamGradeScope mengembalikan classId dan subjectId dari satu baris exam_grades.
func (r *Repository) FindExamGradeScope(ctx context.Context, id string) (string, string, error) {
	if r.pool == nil {
		return "", "", errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var classID, subjectID string
	err := r.pool.QueryRow(qCtx, `
		SELECT class_id::text, subject_id::text FROM exam_grades WHERE id = $1::uuid
	`, id).Scan(&classID, &subjectID)
	if err != nil {
		return "", "", fmt.Errorf("data nilai ujian tidak ditemukan: %w", err)
	}
	return classID, subjectID, nil
}

// ListTeacherExamGrades memuat daftar nilai ujian pada kelas & mapel yang diampu guru.
func (r *Repository) ListTeacherExamGrades(ctx context.Context, teacherID string, bypassScope bool, classID, subjectID, academicYear string, semester int, examType string) ([]TeacherExamGradeRecord, error) {
	if r.pool == nil {
		return nil, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	rows, err := r.pool.Query(qCtx, `
		SELECT eg.id::text, eg.student_profile_id::text, u.full_name, sp.nis,
		       eg.subject_id::text, sub.name, eg.class_id::text, c.name,
		       eg.academic_year, eg.semester, eg.exam_type, eg.score, eg.notes
		FROM exam_grades eg
		INNER JOIN student_profiles sp ON sp.id = eg.student_profile_id
		INNER JOIN users u ON u.id = sp.user_id
		INNER JOIN subjects sub ON sub.id = eg.subject_id
		INNER JOIN classes c ON c.id = eg.class_id
		WHERE ($1 = TRUE OR EXISTS (
		        SELECT 1 FROM schedules sc
		        WHERE sc.teacher_id = $2::uuid AND sc.class_id = eg.class_id AND sc.subject_id = eg.subject_id
		      ))
		  AND ($3 = '' OR eg.class_id::text = $3)
		  AND ($4 = '' OR eg.subject_id::text = $4)
		  AND ($5 = '' OR eg.academic_year = $5)
		  AND ($6 = 0 OR eg.semester = $6)
		  AND ($7 = '' OR eg.exam_type = $7)
		ORDER BY c.name ASC, sub.name ASC, u.full_name ASC, eg.exam_type ASC
	`, bypassScope, teacherID, strings.TrimSpace(classID), strings.TrimSpace(subjectID), strings.TrimSpace(academicYear), semester, strings.ToUpper(strings.TrimSpace(examType)))
	if err != nil {
		return nil, fmt.Errorf("gagal memuat nilai ujian guru: %w", err)
	}
	defer rows.Close()

	items := make([]TeacherExamGradeRecord, 0)
	for rows.Next() {
		var rec TeacherExamGradeRecord
		if scanErr := rows.Scan(
			&rec.ID, &rec.StudentProfileID, &rec.StudentName, &rec.NIS,
			&rec.SubjectID, &rec.SubjectName, &rec.ClassID, &rec.ClassName,
			&rec.AcademicYear, &rec.Semester, &rec.ExamType, &rec.Score, &rec.Notes,
		); scanErr != nil {
			return nil, fmt.Errorf("gagal memindai nilai ujian guru: %w", scanErr)
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

// UpdateExamGrade memperbarui skor dan catatan pada satu baris exam_grades.
func (r *Repository) UpdateExamGrade(ctx context.Context, id, recordedBy string, score float64, notes *string) (TeacherExamGradeRecord, error) {
	if r.pool == nil {
		return TeacherExamGradeRecord{}, errors.New("koneksi pool PostgreSQL belum diinisialisasi")
	}
	qCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var rec TeacherExamGradeRecord
	err := r.pool.QueryRow(qCtx, `
		UPDATE exam_grades
		SET score = $2, notes = $3, recorded_by = $4::uuid, updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING id::text, student_profile_id::text, subject_id::text, class_id::text, academic_year, semester, exam_type, score, notes
	`, id, score, notes, recordedBy).Scan(
		&rec.ID, &rec.StudentProfileID, &rec.SubjectID, &rec.ClassID,
		&rec.AcademicYear, &rec.Semester, &rec.ExamType, &rec.Score, &rec.Notes,
	)
	if err != nil {
		return TeacherExamGradeRecord{}, fmt.Errorf("gagal memperbarui nilai ujian: %w", err)
	}
	return rec, nil
}
