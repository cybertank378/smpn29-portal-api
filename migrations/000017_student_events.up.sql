-- Migrasi 000017: Manajemen Kegiatan Kesiswaan (OSIS/MPK, LDKS, Class Meeting, Upacara)

CREATE TABLE student_events (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title             VARCHAR(200) NOT NULL,
    organizer         VARCHAR(64) NOT NULL CHECK (organizer IN ('OSIS', 'MPK', 'PASKIBRA', 'PRAMUKA', 'SCHOOL')),
    event_date        DATE NOT NULL,
    end_date          DATE,
    location          VARCHAR(120),
    budget_estimate   BIGINT NOT NULL DEFAULT 0 CHECK (budget_estimate >= 0),
    proposal_file_key TEXT,
    status            VARCHAR(24) NOT NULL DEFAULT 'PROPOSED' CHECK (status IN ('PROPOSED', 'APPROVED', 'ONGOING', 'COMPLETED', 'CANCELLED')),
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_student_events_date ON student_events (event_date DESC, status);
