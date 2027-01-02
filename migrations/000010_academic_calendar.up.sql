-- 000010_academic_calendar.up.sql
-- Tabel Kalender Akademik & Hari Libur (dikonsumsi Kurikulum & Portal Publik)

CREATE TABLE academic_calendar_events (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    academic_year  VARCHAR(16) NOT NULL,
    title          VARCHAR(200) NOT NULL,
    description    TEXT,
    category       VARCHAR(32) NOT NULL
                   CHECK (category IN ('HOLIDAY', 'EXAM', 'SCHOOL_EVENT', 'REPORT_CARD')),
    start_date     DATE NOT NULL,
    end_date       DATE NOT NULL,
    is_school_day  BOOLEAN NOT NULL DEFAULT TRUE,
    created_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_calendar_date_order CHECK (end_date >= start_date)
);

CREATE INDEX idx_academic_calendar_year_dates ON academic_calendar_events (academic_year, start_date, end_date);
CREATE INDEX idx_academic_calendar_category ON academic_calendar_events (category);
