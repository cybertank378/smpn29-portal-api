-- 000023_dynamic_rbac.down.sql

DROP TABLE IF EXISTS role_permissions;
DROP INDEX IF EXISTS idx_permissions_module;
DROP TABLE IF EXISTS permissions;

DROP TRIGGER IF EXISTS trg_roles_updated_at ON roles;
ALTER TABLE roles
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS is_active,
    DROP COLUMN IF EXISTS is_system;
