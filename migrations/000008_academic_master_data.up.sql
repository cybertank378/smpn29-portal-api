-- 000008_academic_master_data.up.sql
-- Tabel siklus tahun ajaran & semester aktif untuk Master Data Akademik

CREATE TABLE academic_years (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name             VARCHAR(16) NOT NULL UNIQUE, -- contoh: '2026/2027'
    active_semester  SMALLINT NOT NULL DEFAULT 1 CHECK (active_semester IN (1, 2)),
    is_active        BOOLEAN NOT NULL DEFAULT FALSE,
    start_date       DATE,
    end_date         DATE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_academic_years_date_order CHECK (end_date IS NULL OR start_date IS NULL OR end_date >= start_date)
);

-- Hanya satu tahun ajaran yang boleh berstatus aktif pada satu waktu.
CREATE UNIQUE INDEX uq_academic_years_single_active
    ON academic_years (is_active)
    WHERE is_active = TRUE;

CREATE TRIGGER trg_academic_years_updated_at
    BEFORE UPDATE ON academic_years
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
