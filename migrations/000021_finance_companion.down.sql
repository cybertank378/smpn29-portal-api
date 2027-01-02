DROP TABLE IF EXISTS spj_documents;

ALTER TABLE disbursement_requests
    DROP CONSTRAINT IF EXISTS disbursement_requests_status_check;

ALTER TABLE disbursement_requests
    ADD CONSTRAINT disbursement_requests_status_check
    CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'DISBURSED'));

ALTER TABLE disbursement_requests
    DROP COLUMN IF EXISTS rejection_note,
    DROP COLUMN IF EXISTS disbursed_by,
    DROP COLUMN IF EXISTS approved_at;

DROP INDEX IF EXISTS uq_budget_plan_ref;

ALTER TABLE budget_plans
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS source_reference;
