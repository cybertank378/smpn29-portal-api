-- 000007_complete_all_roles.up.sql
-- Melengkapi tabel terakhir untuk 14 role resmi:
-- 1. supervision_records (Supervisi / PKKS untuk PRINCIPAL)
-- 2. lab_usage_logs (Log penggunaan laboratorium untuk LAB_STAFF)

CREATE TABLE supervision_records (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    teacher_id      UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    supervisor_id   UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    academic_year   VARCHAR(16) NOT NULL,
    semester        SMALLINT NOT NULL CHECK (semester IN (1, 2)),
    supervision_type VARCHAR(32) NOT NULL DEFAULT 'PKKS'
                    CHECK (supervision_type IN ('SUPERVISI', 'PKKS', 'OBSERVASI')),
    visit_date      DATE NOT NULL,
    score           NUMERIC(5,2) CHECK (score IS NULL OR (score >= 0 AND score <= 100)),
    notes           TEXT,
    status          VARCHAR(16) NOT NULL DEFAULT 'SCHEDULED'
                    CHECK (status IN ('SCHEDULED', 'COMPLETED', 'CANCELLED')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_supervision_records_teacher ON supervision_records (teacher_id, visit_date DESC);
CREATE INDEX idx_supervision_records_term ON supervision_records (academic_year, semester);
CREATE TRIGGER trg_supervision_records_updated_at
    BEFORE UPDATE ON supervision_records
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE lab_usage_logs (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    lab_name     VARCHAR(128) NOT NULL,
    teacher_id   UUID REFERENCES users(id) ON DELETE SET NULL,
    class_id     UUID REFERENCES classes(id) ON DELETE SET NULL,
    purpose      VARCHAR(255) NOT NULL,
    started_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at     TIMESTAMPTZ,
    notes        TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_lab_usage_logs_lab_started ON lab_usage_logs (lab_name, started_at DESC);
