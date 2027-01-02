-- 000009_report_card_homeroom_notes.up.sql
-- Kolom catatan wali kelas pada e-Rapor

ALTER TABLE report_cards
    ADD COLUMN IF NOT EXISTS homeroom_notes TEXT;
