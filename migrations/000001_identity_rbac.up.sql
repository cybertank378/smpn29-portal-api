-- 000001_identity_rbac.up.sql
-- Skema Identitas & Multi-Role RBAC untuk smpn29-portal-api (PostgreSQL 16/19)

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Fungsi utilitas untuk memperbarui kolom updated_at secara otomatis
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TABLE users (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sso_sub     VARCHAR(255) UNIQUE,
    username    VARCHAR(100) NOT NULL UNIQUE,
    email       VARCHAR(255) NOT NULL UNIQUE,
    full_name   VARCHAR(255) NOT NULL,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_users_is_active ON users (is_active);
CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(64) NOT NULL UNIQUE,
    name        VARCHAR(128) NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_roles (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id         UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    scope_class_id  UUID, -- FK ke classes(id) ditambahkan pada migrasi 000002
    assigned_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_roles_assignment UNIQUE NULLS NOT DISTINCT (user_id, role_id, scope_class_id)
);

CREATE INDEX idx_user_roles_user_role ON user_roles (user_id, role_id);
CREATE INDEX idx_user_roles_scope_class ON user_roles (scope_class_id) WHERE scope_class_id IS NOT NULL;

CREATE TABLE student_profiles (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    nis               VARCHAR(32) NOT NULL UNIQUE,
    nisn              VARCHAR(20) UNIQUE,
    gender            VARCHAR(16) NOT NULL CHECK (gender IN ('L', 'P')),
    birth_place       VARCHAR(100),
    birth_date        DATE,
    address           TEXT,
    phone             VARCHAR(32),
    current_class_id  UUID, -- FK ke classes(id) ditambahkan pada migrasi 000002
    enrollment_year   SMALLINT,
    status            VARCHAR(24) NOT NULL DEFAULT 'ACTIVE'
                      CHECK (status IN ('ACTIVE', 'GRADUATED', 'TRANSFERRED', 'INACTIVE')),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_student_profiles_current_class ON student_profiles (current_class_id);
CREATE INDEX idx_student_profiles_status ON student_profiles (status);
CREATE TRIGGER trg_student_profiles_updated_at
    BEFORE UPDATE ON student_profiles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE parent_student_links (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    student_profile_id  UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    relationship        VARCHAR(32) NOT NULL DEFAULT 'GUARDIAN'
                        CHECK (relationship IN ('FATHER', 'MOTHER', 'GUARDIAN')),
    is_primary          BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_parent_student_link UNIQUE (parent_user_id, student_profile_id)
);

CREATE INDEX idx_parent_student_links_student ON parent_student_links (student_profile_id);

CREATE TABLE staff_profiles (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    nip                VARCHAR(32) UNIQUE,
    nuptk              VARCHAR(32) UNIQUE,
    employment_status  VARCHAR(32) NOT NULL DEFAULT 'PNS'
                       CHECK (employment_status IN ('PNS', 'PPPK', 'HONORER', 'KONTRAK')),
    position_title     VARCHAR(128),
    phone              VARCHAR(32),
    joined_at          DATE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_staff_profiles_updated_at
    BEFORE UPDATE ON staff_profiles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
