-- 000022_master_data_ssot.down.sql

ALTER TABLE cash_transactions
    DROP CONSTRAINT IF EXISTS cash_transactions_budget_plan_id_fkey,
    ADD CONSTRAINT cash_transactions_budget_plan_id_fkey FOREIGN KEY (budget_plan_id) REFERENCES budget_plans(id) ON DELETE SET NULL;

ALTER TABLE extracurricular_attendances
    DROP CONSTRAINT IF EXISTS extracurricular_attendances_extracurricular_id_fkey,
    ADD CONSTRAINT extracurricular_attendances_extracurricular_id_fkey FOREIGN KEY (extracurricular_id) REFERENCES extracurriculars(id) ON DELETE CASCADE;

ALTER TABLE extracurricular_grades
    DROP CONSTRAINT IF EXISTS extracurricular_grades_extracurricular_id_fkey,
    ADD CONSTRAINT extracurricular_grades_extracurricular_id_fkey FOREIGN KEY (extracurricular_id) REFERENCES extracurriculars(id) ON DELETE CASCADE;

ALTER TABLE teaching_assignments
    DROP CONSTRAINT IF EXISTS teaching_assignments_class_id_fkey,
    ADD CONSTRAINT teaching_assignments_class_id_fkey FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE CASCADE;

ALTER TABLE schedules
    DROP CONSTRAINT IF EXISTS schedules_class_id_fkey,
    ADD CONSTRAINT schedules_class_id_fkey FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE CASCADE;

DROP TRIGGER IF EXISTS trg_budget_plans_updated_at ON budget_plans;

ALTER TABLE budget_plans DROP COLUMN IF EXISTS updated_by;
ALTER TABLE staff_profiles DROP COLUMN IF EXISTS created_by, DROP COLUMN IF EXISTS updated_by;
ALTER TABLE student_profiles DROP COLUMN IF EXISTS created_by, DROP COLUMN IF EXISTS updated_by;
ALTER TABLE library_books DROP COLUMN IF EXISTS created_by, DROP COLUMN IF EXISTS updated_by;
ALTER TABLE assets DROP COLUMN IF EXISTS created_by, DROP COLUMN IF EXISTS updated_by;
ALTER TABLE extracurriculars DROP COLUMN IF EXISTS created_by, DROP COLUMN IF EXISTS updated_by;
ALTER TABLE subjects DROP COLUMN IF EXISTS created_by, DROP COLUMN IF EXISTS updated_by;
ALTER TABLE classes DROP COLUMN IF EXISTS created_by, DROP COLUMN IF EXISTS updated_by;
ALTER TABLE academic_years DROP COLUMN IF EXISTS created_by, DROP COLUMN IF EXISTS updated_by;

ALTER TABLE extracurricular_grades DROP CONSTRAINT IF EXISTS fk_extra_grades_academic_year;
ALTER TABLE exam_schedules DROP CONSTRAINT IF EXISTS fk_exam_schedules_academic_year;
ALTER TABLE teaching_assignments DROP CONSTRAINT IF EXISTS fk_teaching_assign_academic_year;
ALTER TABLE duty_teacher_schedules DROP CONSTRAINT IF EXISTS fk_duty_schedules_academic_year;
ALTER TABLE academic_calendar_events DROP CONSTRAINT IF EXISTS fk_calendar_academic_year;
ALTER TABLE supervision_records DROP CONSTRAINT IF EXISTS fk_supervision_academic_year;
ALTER TABLE ppdb_mpls_records DROP CONSTRAINT IF EXISTS fk_ppdb_mpls_academic_year;
ALTER TABLE exam_grades DROP CONSTRAINT IF EXISTS fk_exam_grades_academic_year;
ALTER TABLE report_cards DROP CONSTRAINT IF EXISTS fk_report_cards_academic_year;
ALTER TABLE teaching_documents DROP CONSTRAINT IF EXISTS fk_teaching_docs_academic_year;
ALTER TABLE extracurricular_members DROP CONSTRAINT IF EXISTS fk_extra_members_academic_year;
ALTER TABLE schedules DROP CONSTRAINT IF EXISTS fk_schedules_academic_year;
ALTER TABLE classes DROP CONSTRAINT IF EXISTS fk_classes_academic_year;

DROP INDEX IF EXISTS idx_assets_room_id;
DROP INDEX IF EXISTS idx_room_bookings_room_id;
DROP INDEX IF EXISTS idx_exam_schedules_room_id;
DROP INDEX IF EXISTS idx_schedules_room_id;

ALTER TABLE student_events DROP COLUMN IF EXISTS room_id;
ALTER TABLE facility_tickets DROP COLUMN IF EXISTS room_id;
ALTER TABLE assets DROP COLUMN IF EXISTS room_id;
ALTER TABLE lab_usage_logs DROP COLUMN IF EXISTS room_id;
ALTER TABLE room_bookings DROP COLUMN IF EXISTS room_id;
ALTER TABLE exam_schedules DROP COLUMN IF EXISTS room_id;
ALTER TABLE schedules DROP COLUMN IF EXISTS room_id;

DROP TRIGGER IF EXISTS trg_rooms_updated_at ON rooms;
DROP INDEX IF EXISTS idx_rooms_type_active;
DROP TABLE IF EXISTS rooms;
