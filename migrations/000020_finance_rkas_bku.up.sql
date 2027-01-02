-- Migrasi 000020: Keuangan Sekolah (RKAS, BKU, Pengajuan Dana)

CREATE TABLE budget_plans (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fiscal_year      INT NOT NULL,
    fund_source      VARCHAR(32) NOT NULL CHECK (fund_source IN ('BOS', 'BOP', 'COMMITTEE', 'OTHER')),
    account_code     VARCHAR(64) NOT NULL,
    activity_name    VARCHAR(200) NOT NULL,
    allocated_amount BIGINT NOT NULL CHECK (allocated_amount > 0),
    status           VARCHAR(24) NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'APPROVED', 'CLOSED')),
    created_by       UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_budget_plans_year_source ON budget_plans (fiscal_year, fund_source, status);

CREATE TABLE cash_transactions (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_plan_id   UUID REFERENCES budget_plans(id) ON DELETE SET NULL,
    transaction_date DATE NOT NULL,
    transaction_type VARCHAR(16) NOT NULL CHECK (transaction_type IN ('INCOME', 'EXPENSE')),
    fund_source      VARCHAR(32) NOT NULL CHECK (fund_source IN ('BOS', 'BOP', 'COMMITTEE', 'OTHER')),
    amount           BIGINT NOT NULL CHECK (amount > 0),
    description      TEXT NOT NULL,
    receipt_number   VARCHAR(64),
    receipt_file_key TEXT,
    recorded_by      UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_cash_transactions_date ON cash_transactions (transaction_date DESC, fund_source, transaction_type);
CREATE INDEX idx_cash_transactions_budget ON cash_transactions (budget_plan_id);

CREATE TABLE disbursement_requests (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_plan_id    UUID NOT NULL REFERENCES budget_plans(id) ON DELETE RESTRICT,
    requester_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    title             VARCHAR(200) NOT NULL,
    amount            BIGINT NOT NULL CHECK (amount > 0),
    purpose           TEXT NOT NULL,
    proposal_file_key TEXT,
    status            VARCHAR(24) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'DISBURSED')),
    approved_by       UUID REFERENCES users(id) ON DELETE SET NULL,
    disbursed_at      TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_disbursement_requests_status ON disbursement_requests (status, created_at DESC);
