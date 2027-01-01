-- 000002_curriculum_attendance_discipline.up.sql
-- Skema Kurikulum, Presensi & Kedisiplinan untuk smpn29-portal-api

CREATE TABLE classes (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                 VARCHAR(32) NOT NULL,
    grade_level          SMALLINT NOT NULL CHECK (grade_level BETWEEN 7 AND 9),
    academic_year        VARCHAR(16) NOT NULL,
    homeroom_teacher_id  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_classes_name_year UNIQUE (name, academic_year)
);

CREATE INDEX idx_classes_academic_year ON classes (academic_year);
CREATE INDEX idx_classes_homeroom_teacher ON classes (homeroom_teacher_id);
CREATE TRIGGER trg_classes_updated_at
    BEFORE UPDATE ON classes
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Tambahkan FK lintas migrasi ke tabel identitas & RBAC
ALTER TABLE user_roles
    ADD CONSTRAINT fk_user_roles_scope_class
    FOREIGN KEY (scope_class_id) REFERENCES classes(id) ON DELETE SET NULL;

ALTER TABLE student_profiles
    ADD CONSTRAINT fk_student_profiles_current_class
    FOREIGN KEY (current_class_id) REFERENCES classes(id) ON DELETE SET NULL;

CREATE TABLE subjects (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(32) NOT NULL UNIQUE,
    name        VARCHAR(128) NOT NULL,
    group_name  VARCHAR(64),
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_subjects_updated_at
    BEFORE UPDATE ON subjects
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE schedules (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    academic_year  VARCHAR(16) NOT NULL,
    semester       SMALLINT NOT NULL CHECK (semester IN (1, 2)),
    class_id       UUID NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    subject_id     UUID NOT NULL REFERENCES subjects(id) ON DELETE RESTRICT,
    teacher_id     UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    room_name      VARCHAR(64),
    day_of_week    SMALLINT NOT NULL CHECK (day_of_week BETWEEN 1 AND 7),
    start_time     TIME NOT NULL,
    end_time       TIME NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_schedules_time_order CHECK (end_time > start_time)
);

CREATE INDEX idx_schedules_class_day ON schedules (class_id, day_of_week, start_time);
CREATE INDEX idx_schedules_teacher_day ON schedules (teacher_id, day_of_week, start_time);
CREATE INDEX idx_schedules_room_day ON schedules (room_name, day_of_week, start_time) WHERE room_name IS NOT NULL;
CREATE TRIGGER trg_schedules_updated_at
    BEFORE UPDATE ON schedules
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE lesson_journals (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id   UUID NOT NULL REFERENCES schedules(id) ON DELETE CASCADE,
    teacher_id    UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    lesson_date   DATE NOT NULL,
    topic         VARCHAR(255) NOT NULL,
    notes         TEXT,
    absent_count  SMALLINT NOT NULL DEFAULT 0 CHECK (absent_count >= 0),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_lesson_journals_schedule_date UNIQUE (schedule_id, lesson_date)
);

CREATE INDEX idx_lesson_journals_teacher_date ON lesson_journals (teacher_id, lesson_date DESC);
CREATE TRIGGER trg_lesson_journals_updated_at
    BEFORE UPDATE ON lesson_journals
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE attendances (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_profile_id  UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    class_id            UUID REFERENCES classes(id) ON DELETE SET NULL,
    date                DATE NOT NULL,
    status              VARCHAR(16) NOT NULL
                        CHECK (status IN ('PRESENT', 'SICK', 'PERMISSION', 'ABSENT', 'LATE')),
    check_in_at         TIMESTAMPTZ,
    check_out_at        TIMESTAMPTZ,
    source              VARCHAR(24) NOT NULL DEFAULT 'MANUAL'
                        CHECK (source IN ('MANUAL', 'QR', 'RFID', 'WORKER_BURST')),
    recorded_by         UUID REFERENCES users(id) ON DELETE SET NULL,
    notes               TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_attendances_student_date UNIQUE (student_profile_id, date)
);

CREATE INDEX idx_attendances_date_class ON attendances (date, class_id);
CREATE INDEX idx_attendances_status_date ON attendances (status, date);
CREATE TRIGGER trg_attendances_updated_at
    BEFORE UPDATE ON attendances
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE leave_requests (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_profile_id  UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    requested_by        UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    start_date          DATE NOT NULL,
    end_date            DATE NOT NULL,
    reason_type         VARCHAR(16) NOT NULL CHECK (reason_type IN ('SICK', 'PERMISSION', 'OTHER')),
    reason_detail       TEXT NOT NULL,
    attachment_key      VARCHAR(512),
    status              VARCHAR(16) NOT NULL DEFAULT 'PENDING'
                        CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED')),
    reviewed_by         UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_leave_requests_date_order CHECK (end_date >= start_date)
);

CREATE INDEX idx_leave_requests_student_status ON leave_requests (student_profile_id, status);
CREATE TRIGGER trg_leave_requests_updated_at
    BEFORE UPDATE ON leave_requests
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE discipline_points (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_profile_id  UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    point_type          VARCHAR(16) NOT NULL CHECK (point_type IN ('MERIT', 'VIOLATION')),
    category            VARCHAR(64) NOT NULL,
    points              INTEGER NOT NULL,
    description         TEXT NOT NULL,
    occurred_on         DATE NOT NULL,
    recorded_by         UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_discipline_points_student_date ON discipline_points (student_profile_id, occurred_on DESC);
CREATE INDEX idx_discipline_points_type ON discipline_points (point_type);

CREATE TABLE extracurriculars (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(128) NOT NULL UNIQUE,
    advisor_id  UUID REFERENCES users(id) ON DELETE SET NULL,
    schedule    VARCHAR(255),
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_extracurriculars_updated_at
    BEFORE UPDATE ON extracurriculars
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE extracurricular_members (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    extracurricular_id  UUID NOT NULL REFERENCES extracurriculars(id) ON DELETE CASCADE,
    student_profile_id  UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    academic_year       VARCHAR(16) NOT NULL,
    member_role         VARCHAR(32) NOT NULL DEFAULT 'MEMBER',
    joined_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_extracurricular_member UNIQUE (extracurricular_id, student_profile_id, academic_year)
);

CREATE INDEX idx_extracurricular_members_student ON extracurricular_members (student_profile_id);

CREATE TABLE teaching_documents (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    teacher_id     UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    subject_id     UUID NOT NULL REFERENCES subjects(id) ON DELETE RESTRICT,
    grade_level    SMALLINT NOT NULL CHECK (grade_level BETWEEN 7 AND 9),
    academic_year  VARCHAR(16) NOT NULL,
    semester       SMALLINT NOT NULL CHECK (semester IN (1, 2)),
    doc_type       VARCHAR(32) NOT NULL
                   CHECK (doc_type IN ('MODUL_AJAR', 'ATP', 'PROTA', 'PROSEM', 'SILABUS', 'OTHER')),
    title          VARCHAR(255) NOT NULL,
    file_key       VARCHAR(512) NOT NULL,
    mime_type      VARCHAR(128),
    file_size      BIGINT CHECK (file_size IS NULL OR file_size >= 0),
    status         VARCHAR(16) NOT NULL DEFAULT 'DRAFT'
                   CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'REJECTED')),
    reviewed_by    UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at    TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_teaching_documents_teacher ON teaching_documents (teacher_id, academic_year, semester);
CREATE INDEX idx_teaching_documents_status ON teaching_documents (status);
CREATE TRIGGER trg_teaching_documents_updated_at
    BEFORE UPDATE ON teaching_documents
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE report_cards (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_profile_id  UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    class_id            UUID NOT NULL REFERENCES classes(id) ON DELETE RESTRICT,
    academic_year       VARCHAR(16) NOT NULL,
    semester            SMALLINT NOT NULL CHECK (semester IN (1, 2)),
    file_key            VARCHAR(512) NOT NULL,
    is_published        BOOLEAN NOT NULL DEFAULT FALSE,
    published_at        TIMESTAMPTZ,
    generated_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_report_cards_student_term UNIQUE (student_profile_id, academic_year, semester)
);

CREATE INDEX idx_report_cards_class_term ON report_cards (class_id, academic_year, semester);
CREATE TRIGGER trg_report_cards_updated_at
    BEFORE UPDATE ON report_cards
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
