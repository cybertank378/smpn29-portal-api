-- Migrasi 000019: Buku Agenda Surat Masuk & Disposisi

CREATE TABLE incoming_letters (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agenda_number VARCHAR(64) NOT NULL UNIQUE,
    letter_number VARCHAR(120) NOT NULL,
    sender        VARCHAR(200) NOT NULL,
    subject       VARCHAR(255) NOT NULL,
    received_date DATE NOT NULL,
    letter_date   DATE,
    urgency       VARCHAR(16) NOT NULL DEFAULT 'NORMAL' CHECK (urgency IN ('NORMAL', 'URGENT', 'CONFIDENTIAL')),
    file_key      TEXT,
    status        VARCHAR(24) NOT NULL DEFAULT 'RECEIVED' CHECK (status IN ('RECEIVED', 'DISPOSED', 'ARCHIVED')),
    recorded_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_incoming_letters_date ON incoming_letters (received_date DESC, status, urgency);

CREATE TABLE letter_dispositions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    incoming_letter_id UUID NOT NULL REFERENCES incoming_letters(id) ON DELETE CASCADE,
    from_user_id       UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    to_user_id         UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    instruction        TEXT NOT NULL,
    due_date           DATE,
    status             VARCHAR(24) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'IN_PROGRESS', 'COMPLETED')),
    completed_at       TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_letter_dispositions_letter ON letter_dispositions (incoming_letter_id, created_at DESC);
CREATE INDEX idx_letter_dispositions_recipient ON letter_dispositions (to_user_id, status);
