-- Migrasi 000013: Pembagian Tugas Mengajar (SK Mengajar) & Beban Jam Pelajaran (JP)

CREATE TABLE teaching_assignments (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    academic_year VARCHAR(16) NOT NULL,
    semester      INT NOT NULL CHECK (semester IN (1, 2)),
    teacher_id    UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    subject_id    UUID NOT NULL REFERENCES subjects(id) ON DELETE RESTRICT,
    class_id      UUID NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    weekly_hours  INT NOT NULL CHECK (weekly_hours > 0),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_teaching_assignment UNIQUE (academic_year, semester, subject_id, class_id)
);

CREATE INDEX idx_teaching_assignments_teacher ON teaching_assignments (teacher_id, academic_year, semester);
CREATE INDEX idx_teaching_assignments_class ON teaching_assignments (class_id, academic_year, semester);
