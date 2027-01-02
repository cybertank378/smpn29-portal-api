-- 000011_notifications.up.sql
-- Pusat Notifikasi In-App (terhubung dengan worker-service NOTIFY_BROADCAST)

CREATE TABLE notifications (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title        VARCHAR(200) NOT NULL,
    body         TEXT NOT NULL,
    category     VARCHAR(32) NOT NULL DEFAULT 'SYSTEM'
                 CHECK (category IN ('ATTENDANCE', 'LEAVE', 'GRADE', 'ANNOUNCEMENT', 'SYSTEM')),
    entity_type  VARCHAR(64),
    entity_id    VARCHAR(64),
    is_read      BOOLEAN NOT NULL DEFAULT FALSE,
    read_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notifications_user_read_created
    ON notifications (user_id, is_read, created_at DESC);
