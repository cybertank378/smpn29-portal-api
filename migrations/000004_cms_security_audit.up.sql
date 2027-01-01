-- 000004_cms_security_audit.up.sql
-- Skema CMS Publik, Alumni, Pengaduan & Audit Keamanan

CREATE TABLE articles (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug             VARCHAR(255) NOT NULL UNIQUE,
    title            VARCHAR(255) NOT NULL,
    excerpt          TEXT,
    content          TEXT NOT NULL,
    cover_image_key  VARCHAR(512),
    category         VARCHAR(64) NOT NULL DEFAULT 'NEWS',
    author_id        UUID REFERENCES users(id) ON DELETE SET NULL,
    status           VARCHAR(16) NOT NULL DEFAULT 'DRAFT'
                     CHECK (status IN ('DRAFT', 'PUBLISHED', 'ARCHIVED')),
    published_at     TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_articles_status_published ON articles (status, published_at DESC);
CREATE INDEX idx_articles_category ON articles (category);
CREATE TRIGGER trg_articles_updated_at
    BEFORE UPDATE ON articles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE hero_banners (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title          VARCHAR(255) NOT NULL,
    subtitle       TEXT,
    image_key      VARCHAR(512) NOT NULL,
    cta_label      VARCHAR(64),
    cta_url        VARCHAR(512),
    display_order  SMALLINT NOT NULL DEFAULT 0,
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_hero_banners_active_order ON hero_banners (is_active, display_order);
CREATE TRIGGER trg_hero_banners_updated_at
    BEFORE UPDATE ON hero_banners
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE announcements (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title            VARCHAR(255) NOT NULL,
    content          TEXT NOT NULL,
    target_audience  VARCHAR(32) NOT NULL DEFAULT 'ALL'
                     CHECK (target_audience IN ('ALL', 'STUDENT', 'PARENT', 'STAFF')),
    is_pinned        BOOLEAN NOT NULL DEFAULT FALSE,
    starts_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ends_at          TIMESTAMPTZ,
    created_by       UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_announcements_audience_starts ON announcements (target_audience, is_pinned DESC, starts_at DESC);
CREATE TRIGGER trg_announcements_updated_at
    BEFORE UPDATE ON announcements
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE public_feedbacks (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sender_name    VARCHAR(128) NOT NULL,
    sender_email   VARCHAR(255),
    sender_phone   VARCHAR(32),
    category       VARCHAR(32) NOT NULL DEFAULT 'SUGGESTION'
                   CHECK (category IN ('SUGGESTION', 'COMPLAINT', 'QUESTION', 'APPRECIATION')),
    subject        VARCHAR(255) NOT NULL,
    message        TEXT NOT NULL,
    status         VARCHAR(16) NOT NULL DEFAULT 'NEW'
                   CHECK (status IN ('NEW', 'IN_REVIEW', 'RESOLVED', 'CLOSED')),
    handled_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    response_note  TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_public_feedbacks_status ON public_feedbacks (status, created_at DESC);
CREATE TRIGGER trg_public_feedbacks_updated_at
    BEFORE UPDATE ON public_feedbacks
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE alumni_records (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name        VARCHAR(255) NOT NULL,
    nisn             VARCHAR(20),
    graduation_year  SMALLINT NOT NULL,
    current_school   VARCHAR(255),
    occupation       VARCHAR(255),
    email            VARCHAR(255),
    phone            VARCHAR(32),
    is_verified      BOOLEAN NOT NULL DEFAULT FALSE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_alumni_records_graduation_year ON alumni_records (graduation_year DESC);
CREATE TRIGGER trg_alumni_records_updated_at
    BEFORE UPDATE ON alumni_records
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE audit_logs (
    id           BIGSERIAL PRIMARY KEY,
    actor_id     UUID REFERENCES users(id) ON DELETE SET NULL,
    action       VARCHAR(64) NOT NULL,
    entity_type  VARCHAR(64) NOT NULL,
    entity_id    VARCHAR(128),
    ip_address   INET,
    user_agent   TEXT,
    metadata     JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_actor_created ON audit_logs (actor_id, created_at DESC);
CREATE INDEX idx_audit_logs_entity ON audit_logs (entity_type, entity_id);
CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at DESC);
