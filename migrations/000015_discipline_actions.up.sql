-- Migrasi 000015: Tindak Lanjut Kedisiplinan (SP1-SP3 & Panggilan Orang Tua)

CREATE TABLE student_discipline_actions (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_profile_id   UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    action_type          VARCHAR(24) NOT NULL CHECK (action_type IN ('SP1', 'SP2', 'SP3', 'PARENT_CALL', 'SUSPENSION')),
    total_points_at_issue INT NOT NULL DEFAULT 0,
    reason               TEXT NOT NULL,
    scheduled_date       DATE,
    status               VARCHAR(24) NOT NULL DEFAULT 'ISSUED' CHECK (status IN ('ISSUED', 'DELIVERED', 'RESOLVED')),
    resolution_notes     TEXT,
    issued_by            UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_discipline_actions_student ON student_discipline_actions (student_profile_id, created_at DESC);
CREATE INDEX idx_discipline_actions_status ON student_discipline_actions (status, action_type);
