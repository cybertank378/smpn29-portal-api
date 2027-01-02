-- Migrasi 000021: Tabel Pendamping RKAS (ARKAS/e-BOP), Perluasan Pengajuan Dana & Brankas Digital SPJ

ALTER TABLE budget_plans
    ADD COLUMN IF NOT EXISTS source_reference VARCHAR(64),
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

CREATE UNIQUE INDEX IF NOT EXISTS uq_budget_plan_ref
    ON budget_plans (fiscal_year, fund_source, account_code, activity_name);

ALTER TABLE disbursement_requests
    ADD COLUMN IF NOT EXISTS approved_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS disbursed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS rejection_note TEXT;

ALTER TABLE disbursement_requests
    DROP CONSTRAINT IF EXISTS disbursement_requests_status_check;

ALTER TABLE disbursement_requests
    ADD CONSTRAINT disbursement_requests_status_check
    CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'DISBURSED', 'SPJ_VERIFIED'));

CREATE TABLE IF NOT EXISTS spj_documents (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    disbursement_id UUID NOT NULL REFERENCES disbursement_requests(id) ON DELETE CASCADE,
    doc_type        VARCHAR(32) NOT NULL CHECK (doc_type IN ('RECEIPT', 'TAX_INVOICE', 'BAST', 'PHOTO', 'OTHER')),
    title           VARCHAR(200) NOT NULL,
    file_key        TEXT NOT NULL,
    uploaded_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_spj_documents_disbursement ON spj_documents (disbursement_id, created_at DESC);
