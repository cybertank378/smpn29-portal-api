-- 000003_counseling_letters_facilities_library.up.sql
-- Skema BK (terisolasi RBAC ketat), Persuratan QR, Approval, Sarpras & Perpustakaan

-- Data sensitif BK: akses wajib dibatasi hanya untuk COUNSELOR/PRINCIPAL/ADMIN sesuai kebijakan RBAC.
CREATE TABLE counseling_logs (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_profile_id  UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    counselor_id        UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    session_date        DATE NOT NULL,
    category            VARCHAR(64) NOT NULL,
    risk_level          VARCHAR(16) NOT NULL DEFAULT 'LOW'
                        CHECK (risk_level IN ('LOW', 'MEDIUM', 'HIGH')),
    summary             TEXT NOT NULL,
    action_plan         TEXT,
    follow_up_date      DATE,
    is_confidential     BOOLEAN NOT NULL DEFAULT TRUE,
    status              VARCHAR(16) NOT NULL DEFAULT 'OPEN'
                        CHECK (status IN ('OPEN', 'MONITORING', 'CLOSED')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_counseling_logs_student_date ON counseling_logs (student_profile_id, session_date DESC);
CREATE INDEX idx_counseling_logs_counselor ON counseling_logs (counselor_id);
CREATE INDEX idx_counseling_logs_risk_status ON counseling_logs (risk_level, status);
CREATE TRIGGER trg_counseling_logs_updated_at
    BEFORE UPDATE ON counseling_logs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Sequence untuk penomoran surat otomatis
CREATE SEQUENCE letters_number_seq START 1;

CREATE TABLE letters (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    seq_number      BIGINT NOT NULL DEFAULT nextval('letters_number_seq'),
    letter_number   VARCHAR(100) NOT NULL UNIQUE,
    qr_token        VARCHAR(128) NOT NULL UNIQUE,
    category        VARCHAR(32) NOT NULL,
    subject         VARCHAR(255) NOT NULL,
    recipient       VARCHAR(255),
    signer_user_id  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_by      UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    file_key        VARCHAR(512),
    status          VARCHAR(16) NOT NULL DEFAULT 'DRAFT'
                    CHECK (status IN ('DRAFT', 'WAITING_APPROVAL', 'ISSUED', 'REVOKED')),
    issued_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_letters_category_status ON letters (category, status);
CREATE INDEX idx_letters_created_by ON letters (created_by);
CREATE TRIGGER trg_letters_updated_at
    BEFORE UPDATE ON letters
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE approval_requests (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type     VARCHAR(64) NOT NULL,
    entity_id       UUID NOT NULL,
    requested_by    UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    approver_id     UUID REFERENCES users(id) ON DELETE SET NULL,
    title           VARCHAR(255) NOT NULL,
    notes           TEXT,
    status          VARCHAR(16) NOT NULL DEFAULT 'PENDING'
                    CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'CANCELLED')),
    decision_notes  TEXT,
    decided_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_approval_requests_status ON approval_requests (status, created_at DESC);
CREATE INDEX idx_approval_requests_entity ON approval_requests (entity_type, entity_id);
CREATE INDEX idx_approval_requests_approver ON approval_requests (approver_id, status);
CREATE TRIGGER trg_approval_requests_updated_at
    BEFORE UPDATE ON approval_requests
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE assets (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    asset_code   VARCHAR(64) NOT NULL UNIQUE,
    name         VARCHAR(255) NOT NULL,
    category     VARCHAR(64) NOT NULL,
    location     VARCHAR(128) NOT NULL,
    condition    VARCHAR(24) NOT NULL DEFAULT 'GOOD'
                 CHECK (condition IN ('GOOD', 'MINOR_DAMAGE', 'MAJOR_DAMAGE', 'RETIRED')),
    acquired_at  DATE,
    notes        TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_assets_category_condition ON assets (category, condition);
CREATE INDEX idx_assets_location ON assets (location);
CREATE TRIGGER trg_assets_updated_at
    BEFORE UPDATE ON assets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE facility_tickets (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_code   VARCHAR(32) NOT NULL UNIQUE,
    asset_id      UUID REFERENCES assets(id) ON DELETE SET NULL,
    reported_by   UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    assigned_to   UUID REFERENCES users(id) ON DELETE SET NULL,
    location      VARCHAR(128) NOT NULL,
    title         VARCHAR(255) NOT NULL,
    description   TEXT NOT NULL,
    priority      VARCHAR(16) NOT NULL DEFAULT 'MEDIUM'
                  CHECK (priority IN ('LOW', 'MEDIUM', 'HIGH', 'URGENT')),
    status        VARCHAR(16) NOT NULL DEFAULT 'OPEN'
                  CHECK (status IN ('OPEN', 'IN_PROGRESS', 'RESOLVED', 'CLOSED')),
    photo_key     VARCHAR(512),
    resolved_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_facility_tickets_status_priority ON facility_tickets (status, priority);
CREATE INDEX idx_facility_tickets_reported_by ON facility_tickets (reported_by);
CREATE TRIGGER trg_facility_tickets_updated_at
    BEFORE UPDATE ON facility_tickets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE room_bookings (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    room_name     VARCHAR(128) NOT NULL,
    booked_by     UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    purpose       VARCHAR(255) NOT NULL,
    start_at      TIMESTAMPTZ NOT NULL,
    end_at        TIMESTAMPTZ NOT NULL,
    status        VARCHAR(16) NOT NULL DEFAULT 'PENDING'
                  CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'CANCELLED')),
    approved_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_room_bookings_time_order CHECK (end_at > start_at)
);

CREATE INDEX idx_room_bookings_room_time ON room_bookings (room_name, start_at, end_at);
CREATE INDEX idx_room_bookings_status ON room_bookings (status);
CREATE TRIGGER trg_room_bookings_updated_at
    BEFORE UPDATE ON room_bookings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE library_books (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    isbn              VARCHAR(32) UNIQUE,
    title             VARCHAR(255) NOT NULL,
    author            VARCHAR(255),
    publisher         VARCHAR(255),
    publication_year  SMALLINT,
    category          VARCHAR(64),
    shelf_location    VARCHAR(64),
    total_copies      INTEGER NOT NULL DEFAULT 1 CHECK (total_copies >= 0),
    available_copies  INTEGER NOT NULL DEFAULT 1 CHECK (available_copies >= 0),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_library_books_copies CHECK (available_copies <= total_copies)
);

CREATE INDEX idx_library_books_category ON library_books (category);
CREATE INDEX idx_library_books_title ON library_books (title);
CREATE TRIGGER trg_library_books_updated_at
    BEFORE UPDATE ON library_books
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE library_loans (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    book_id           UUID NOT NULL REFERENCES library_books(id) ON DELETE RESTRICT,
    borrower_user_id  UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    processed_by      UUID REFERENCES users(id) ON DELETE SET NULL,
    borrowed_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    due_at            TIMESTAMPTZ NOT NULL,
    returned_at       TIMESTAMPTZ,
    status            VARCHAR(16) NOT NULL DEFAULT 'BORROWED'
                      CHECK (status IN ('BORROWED', 'RETURNED', 'OVERDUE', 'LOST')),
    fine_amount       INTEGER NOT NULL DEFAULT 0 CHECK (fine_amount >= 0),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_library_loans_borrower_status ON library_loans (borrower_user_id, status);
CREATE INDEX idx_library_loans_due_at ON library_loans (due_at) WHERE status = 'BORROWED';
CREATE TRIGGER trg_library_loans_updated_at
    BEFORE UPDATE ON library_loans
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
