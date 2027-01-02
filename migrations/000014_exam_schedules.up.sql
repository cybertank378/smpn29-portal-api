-- Migrasi 000014: Manajemen Ujian (PTS/UTS/PAS/PAT/UAS) & Penjadwalan Pengawas Ruang

CREATE TABLE exam_schedules (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    academic_year      VARCHAR(16) NOT NULL,
    semester           INT NOT NULL CHECK (semester IN (1, 2)),
    exam_type          VARCHAR(16) NOT NULL CHECK (exam_type IN ('PTS', 'UTS', 'PAS', 'PAT', 'UAS')),
    grade_level        INT NOT NULL CHECK (grade_level IN (7, 8, 9)),
    subject_id         UUID NOT NULL REFERENCES subjects(id) ON DELETE RESTRICT,
    exam_date          DATE NOT NULL,
    start_time         TIME NOT NULL,
    end_time           TIME NOT NULL,
    room_name          VARCHAR(64),
    proctor_teacher_id UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_exam_schedule_time CHECK (end_time > start_time)
);

CREATE INDEX idx_exam_schedules_date ON exam_schedules (exam_date, start_time);
CREATE INDEX idx_exam_schedules_room ON exam_schedules (exam_date, room_name);
CREATE INDEX idx_exam_schedules_proctor ON exam_schedules (exam_date, proctor_teacher_id);
