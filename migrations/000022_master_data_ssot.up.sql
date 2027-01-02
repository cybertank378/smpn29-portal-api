-- 000022_master_data_ssot.up.sql
-- Standardisasi Master Data (SSOT):
-- 1. Tabel master rooms (menyatukan room_name / lab_name / location)
-- 2. Kolom FK opsional room_id (non-destruktif) pada 7 tabel transaksi
-- 3. Backfill academic_years & FK academic_year ON UPDATE CASCADE ON DELETE RESTRICT
-- 4. Kolom audit created_by / updated_by & trigger updated_at pada tabel master
-- 5. Penguatan ON DELETE RESTRICT pada relasi master transaksi berisiko

CREATE TABLE IF NOT EXISTS rooms (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(32) NOT NULL UNIQUE,
    name        VARCHAR(128) NOT NULL,
    room_type   VARCHAR(24) NOT NULL DEFAULT 'CLASSROOM'
                CHECK (room_type IN ('CLASSROOM', 'LAB', 'HALL', 'OFFICE', 'FIELD', 'OTHER')),
    building    VARCHAR(64),
    capacity    SMALLINT CHECK (capacity IS NULL OR capacity > 0),
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_rooms_type_active ON rooms (room_type, is_active);
DROP TRIGGER IF EXISTS trg_rooms_updated_at ON rooms;
CREATE TRIGGER trg_rooms_updated_at
    BEFORE UPDATE ON rooms
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Kolom room_id opsional (expand-and-contract agar aman untuk data produksi berjalan)
ALTER TABLE schedules ADD COLUMN IF NOT EXISTS room_id UUID REFERENCES rooms(id) ON DELETE RESTRICT;
ALTER TABLE exam_schedules ADD COLUMN IF NOT EXISTS room_id UUID REFERENCES rooms(id) ON DELETE RESTRICT;
ALTER TABLE room_bookings ADD COLUMN IF NOT EXISTS room_id UUID REFERENCES rooms(id) ON DELETE RESTRICT;
ALTER TABLE lab_usage_logs ADD COLUMN IF NOT EXISTS room_id UUID REFERENCES rooms(id) ON DELETE RESTRICT;
ALTER TABLE assets ADD COLUMN IF NOT EXISTS room_id UUID REFERENCES rooms(id) ON DELETE RESTRICT;
ALTER TABLE facility_tickets ADD COLUMN IF NOT EXISTS room_id UUID REFERENCES rooms(id) ON DELETE RESTRICT;
ALTER TABLE student_events ADD COLUMN IF NOT EXISTS room_id UUID REFERENCES rooms(id) ON DELETE RESTRICT;

CREATE INDEX IF NOT EXISTS idx_schedules_room_id ON schedules (room_id) WHERE room_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_exam_schedules_room_id ON exam_schedules (room_id) WHERE room_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_room_bookings_room_id ON room_bookings (room_id) WHERE room_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_assets_room_id ON assets (room_id) WHERE room_id IS NOT NULL;

-- Backfill non-destruktif academic_years dari seluruh nilai eksisting agar FK tidak gagal
INSERT INTO academic_years (name, active_semester, is_active)
SELECT DISTINCT y.academic_year, 1, FALSE
FROM (
    SELECT academic_year FROM classes
    UNION SELECT academic_year FROM schedules
    UNION SELECT academic_year FROM extracurricular_members
    UNION SELECT academic_year FROM teaching_documents
    UNION SELECT academic_year FROM report_cards
    UNION SELECT academic_year FROM exam_grades
    UNION SELECT academic_year FROM ppdb_mpls_records
    UNION SELECT academic_year FROM supervision_records
    UNION SELECT academic_year FROM academic_calendar_events
    UNION SELECT academic_year FROM duty_teacher_schedules
    UNION SELECT academic_year FROM teaching_assignments
    UNION SELECT academic_year FROM exam_schedules
    UNION SELECT academic_year FROM extracurricular_grades
) y
WHERE y.academic_year IS NOT NULL AND btrim(y.academic_year) <> ''
ON CONFLICT (name) DO NOTHING;

-- FK integritas academic_year -> academic_years(name)
ALTER TABLE classes
    ADD CONSTRAINT fk_classes_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE schedules
    ADD CONSTRAINT fk_schedules_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE extracurricular_members
    ADD CONSTRAINT fk_extra_members_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE teaching_documents
    ADD CONSTRAINT fk_teaching_docs_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE report_cards
    ADD CONSTRAINT fk_report_cards_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE exam_grades
    ADD CONSTRAINT fk_exam_grades_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE ppdb_mpls_records
    ADD CONSTRAINT fk_ppdb_mpls_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE supervision_records
    ADD CONSTRAINT fk_supervision_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE academic_calendar_events
    ADD CONSTRAINT fk_calendar_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE duty_teacher_schedules
    ADD CONSTRAINT fk_duty_schedules_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE teaching_assignments
    ADD CONSTRAINT fk_teaching_assign_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE exam_schedules
    ADD CONSTRAINT fk_exam_schedules_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE extracurricular_grades
    ADD CONSTRAINT fk_extra_grades_academic_year
    FOREIGN KEY (academic_year) REFERENCES academic_years(name) ON UPDATE CASCADE ON DELETE RESTRICT;

-- Kolom audit created_by / updated_by pada tabel Master Data
ALTER TABLE academic_years
    ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_by UUID REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE classes
    ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_by UUID REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE subjects
    ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_by UUID REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE extracurriculars
    ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_by UUID REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE assets
    ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_by UUID REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE library_books
    ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_by UUID REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE student_profiles
    ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_by UUID REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE staff_profiles
    ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS updated_by UUID REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE budget_plans
    ADD COLUMN IF NOT EXISTS updated_by UUID REFERENCES users(id) ON DELETE SET NULL;

DROP TRIGGER IF EXISTS trg_budget_plans_updated_at ON budget_plans;
CREATE TRIGGER trg_budget_plans_updated_at
    BEFORE UPDATE ON budget_plans
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Penguatan ON DELETE RESTRICT untuk mencegah penghapusan master merusak riwayat transaksi
ALTER TABLE schedules
    DROP CONSTRAINT IF EXISTS schedules_class_id_fkey,
    ADD CONSTRAINT schedules_class_id_fkey FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE RESTRICT;

ALTER TABLE teaching_assignments
    DROP CONSTRAINT IF EXISTS teaching_assignments_class_id_fkey,
    ADD CONSTRAINT teaching_assignments_class_id_fkey FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE RESTRICT;

ALTER TABLE extracurricular_grades
    DROP CONSTRAINT IF EXISTS extracurricular_grades_extracurricular_id_fkey,
    ADD CONSTRAINT extracurricular_grades_extracurricular_id_fkey FOREIGN KEY (extracurricular_id) REFERENCES extracurriculars(id) ON DELETE RESTRICT;

ALTER TABLE extracurricular_attendances
    DROP CONSTRAINT IF EXISTS extracurricular_attendances_extracurricular_id_fkey,
    ADD CONSTRAINT extracurricular_attendances_extracurricular_id_fkey FOREIGN KEY (extracurricular_id) REFERENCES extracurriculars(id) ON DELETE RESTRICT;

ALTER TABLE cash_transactions
    DROP CONSTRAINT IF EXISTS cash_transactions_budget_plan_id_fkey,
    ADD CONSTRAINT cash_transactions_budget_plan_id_fkey FOREIGN KEY (budget_plan_id) REFERENCES budget_plans(id) ON DELETE RESTRICT;
