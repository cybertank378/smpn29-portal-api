-- 000008_academic_master_data.down.sql

DROP TRIGGER IF EXISTS trg_academic_years_updated_at ON academic_years;
DROP INDEX IF EXISTS uq_academic_years_single_active;
DROP TABLE IF EXISTS academic_years;
