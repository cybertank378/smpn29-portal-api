-- 000005_exam_grades.up.sql
-- Tabel nilai ujian (Tengah Semester: PTS/UTS, Semester: PAS/PAT/UAS, dan Tugas)
-- Mendukung bulk import idempoten serta laporan nilai per kelas, semester, dan tahun ajaran.

CREATE TABLE exam_grades (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_profile_id  UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    subject_id          UUID NOT NULL REFERENCES subjects(id) ON DELETE RESTRICT,
    class_id            UUID NOT NULL REFERENCES classes(id) ON DELETE RESTRICT,
    academic_year       VARCHAR(16) NOT NULL,
    semester            SMALLINT NOT NULL CHECK (semester IN (1, 2)),
    exam_type           VARCHAR(16) NOT NULL CHECK (exam_type IN ('PTS', 'UTS', 'PAS', 'PAT', 'UAS', 'TUGAS')),
    score               NUMERIC(5,2) NOT NULL CHECK (score >= 0 AND score <= 100),
    notes               TEXT,
    recorded_by         UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_exam_grades_term_type UNIQUE (student_profile_id, subject_id, academic_year, semester, exam_type)
);

CREATE INDEX idx_exam_grades_class_term ON exam_grades (class_id, academic_year, semester, exam_type);
CREATE INDEX idx_exam_grades_student_term ON exam_grades (student_profile_id, academic_year, semester);
CREATE TRIGGER trg_exam_grades_updated_at
    BEFORE UPDATE ON exam_grades
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
