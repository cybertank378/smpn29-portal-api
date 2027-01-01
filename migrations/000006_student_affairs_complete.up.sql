-- 000006_student_affairs_complete.up.sql
-- Melengkapi fitur Wakabid Kesiswaan:
-- 1. student_achievements (prestasi lomba + sertifikat R2)
-- 2. ppdb_mpls_records (daftar ulang PPDB & peserta/kelompok MPLS)
-- 3. counseling_referrals (rujukan Kesiswaan -> BK tanpa membuka privasi counseling_logs)

CREATE TABLE student_achievements (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_profile_id  UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    title               VARCHAR(255) NOT NULL,
    level               VARCHAR(24) NOT NULL
                        CHECK (level IN ('SCHOOL', 'DISTRICT', 'CITY', 'PROVINCE', 'NATIONAL', 'INTERNATIONAL')),
    rank_label          VARCHAR(64) NOT NULL,
    organizer           VARCHAR(255),
    event_date          DATE NOT NULL,
    certificate_key     VARCHAR(512),
    recorded_by         UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_student_achievements_student_date ON student_achievements (student_profile_id, event_date DESC);
CREATE INDEX idx_student_achievements_level ON student_achievements (level);
CREATE TRIGGER trg_student_achievements_updated_at
    BEFORE UPDATE ON student_achievements
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE ppdb_mpls_records (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name      VARCHAR(255) NOT NULL,
    nisn           VARCHAR(20),
    program_type   VARCHAR(16) NOT NULL CHECK (program_type IN ('PPDB', 'MPLS')),
    academic_year  VARCHAR(16) NOT NULL,
    group_name     VARCHAR(64),
    status         VARCHAR(16) NOT NULL DEFAULT 'REGISTERED'
                   CHECK (status IN ('REGISTERED', 'VERIFIED', 'ACTIVE', 'COMPLETED', 'CANCELLED')),
    notes          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ppdb_mpls_program_year ON ppdb_mpls_records (program_type, academic_year, status);
CREATE TRIGGER trg_ppdb_mpls_records_updated_at
    BEFORE UPDATE ON ppdb_mpls_records
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE counseling_referrals (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_profile_id  UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    referred_by         UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    reason              TEXT NOT NULL,
    urgency             VARCHAR(16) NOT NULL DEFAULT 'MEDIUM'
                        CHECK (urgency IN ('LOW', 'MEDIUM', 'HIGH')),
    status              VARCHAR(16) NOT NULL DEFAULT 'OPEN'
                        CHECK (status IN ('OPEN', 'ACCEPTED', 'CLOSED')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_counseling_referrals_status ON counseling_referrals (status, urgency, created_at DESC);
CREATE INDEX idx_counseling_referrals_student ON counseling_referrals (student_profile_id);
CREATE TRIGGER trg_counseling_referrals_updated_at
    BEFORE UPDATE ON counseling_referrals
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
