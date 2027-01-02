-- Migrasi 000016: Presensi Latihan & Nilai Predikat Ekstrakurikuler untuk e-Rapor

CREATE TABLE extracurricular_attendances (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    extracurricular_id UUID NOT NULL REFERENCES extracurriculars(id) ON DELETE CASCADE,
    student_profile_id UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    session_date       DATE NOT NULL,
    status             VARCHAR(16) NOT NULL CHECK (status IN ('PRESENT', 'SICK', 'PERMISSION', 'ABSENT')),
    notes              TEXT,
    recorded_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_extra_attendance UNIQUE (extracurricular_id, student_profile_id, session_date)
);

CREATE INDEX idx_extra_attendances_date ON extracurricular_attendances (extracurricular_id, session_date DESC);

CREATE TABLE extracurricular_grades (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    extracurricular_id UUID NOT NULL REFERENCES extracurriculars(id) ON DELETE CASCADE,
    student_profile_id UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    academic_year      VARCHAR(16) NOT NULL,
    semester           INT NOT NULL CHECK (semester IN (1, 2)),
    predicate          VARCHAR(8) NOT NULL CHECK (predicate IN ('A', 'B', 'C', 'D')),
    description        TEXT NOT NULL,
    graded_by          UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_extra_grade UNIQUE (extracurricular_id, student_profile_id, academic_year, semester)
);

CREATE INDEX idx_extra_grades_period ON extracurricular_grades (extracurricular_id, academic_year, semester);
