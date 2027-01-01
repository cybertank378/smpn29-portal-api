-- 000002_curriculum_attendance_discipline.down.sql

DROP TABLE IF EXISTS report_cards;
DROP TABLE IF EXISTS teaching_documents;
DROP TABLE IF EXISTS extracurricular_members;
DROP TABLE IF EXISTS extracurriculars;
DROP TABLE IF EXISTS discipline_points;
DROP TABLE IF EXISTS leave_requests;
DROP TABLE IF EXISTS attendances;
DROP TABLE IF EXISTS lesson_journals;
DROP TABLE IF EXISTS schedules;
DROP TABLE IF EXISTS subjects;

ALTER TABLE student_profiles DROP CONSTRAINT IF EXISTS fk_student_profiles_current_class;
ALTER TABLE user_roles DROP CONSTRAINT IF EXISTS fk_user_roles_scope_class;

DROP TABLE IF EXISTS classes;
