-- Migrasi 000012: Penjadwalan & Operasional Guru Piket

CREATE TABLE duty_teacher_schedules (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    academic_year   VARCHAR(16) NOT NULL,
    semester        INT NOT NULL CHECK (semester IN (1, 2)),
    day_of_week     INT NOT NULL CHECK (day_of_week BETWEEN 1 AND 6),
    teacher_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    is_coordinator  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_duty_teacher_schedule UNIQUE (academic_year, semester, day_of_week, teacher_id)
);

CREATE INDEX idx_duty_teacher_schedules_day ON duty_teacher_schedules (day_of_week, teacher_id);

CREATE TABLE teacher_absences (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    absence_date          DATE NOT NULL,
    teacher_id            UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    schedule_id           UUID REFERENCES schedules(id) ON DELETE SET NULL,
    reason                VARCHAR(32) NOT NULL CHECK (reason IN ('SICK', 'PERMISSION', 'DUTY', 'UNKNOWN')),
    substitute_teacher_id UUID REFERENCES users(id) ON DELETE SET NULL,
    task_notes            TEXT,
    recorded_by           UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_teacher_absences_date ON teacher_absences (absence_date DESC, teacher_id);

CREATE TABLE student_gate_passes (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pass_date          DATE NOT NULL,
    student_profile_id UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    pass_type          VARCHAR(24) NOT NULL CHECK (pass_type IN ('LATE_ENTRY', 'EARLY_LEAVE')),
    pass_time          TIME NOT NULL,
    reason             TEXT NOT NULL,
    picked_up_by       VARCHAR(120),
    recorded_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_student_gate_passes_date ON student_gate_passes (pass_date DESC, pass_type);

CREATE TABLE duty_logs (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    log_date       DATE NOT NULL,
    category       VARCHAR(32) NOT NULL CHECK (category IN ('INCIDENT', 'VISITOR', 'FACILITY', 'GENERAL')),
    visitor_name   VARCHAR(120),
    visitor_origin VARCHAR(120),
    description    TEXT NOT NULL,
    recorded_by    UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_duty_logs_date ON duty_logs (log_date DESC, category);
