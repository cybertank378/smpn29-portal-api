-- 000001_identity_rbac.down.sql

DROP TABLE IF EXISTS staff_profiles;
DROP TABLE IF EXISTS parent_student_links;
DROP TABLE IF EXISTS student_profiles;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS roles;
DROP TABLE IF EXISTS users;
DROP FUNCTION IF EXISTS set_updated_at();
