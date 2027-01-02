-- 000009_report_card_homeroom_notes.down.sql

ALTER TABLE report_cards
    DROP COLUMN IF EXISTS homeroom_notes;
