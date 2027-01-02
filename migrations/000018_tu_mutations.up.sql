-- Migrasi 000018: Riwayat Mutasi Siswa (Tata Usaha)

CREATE TABLE student_mutations (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    student_profile_id          UUID NOT NULL REFERENCES student_profiles(id) ON DELETE CASCADE,
    mutation_type               VARCHAR(24) NOT NULL CHECK (mutation_type IN ('IN', 'OUT', 'GRADUATED', 'DROPOUT')),
    mutation_date               DATE NOT NULL,
    origin_or_destination_school VARCHAR(200),
    reason                      TEXT,
    letter_id                   UUID REFERENCES letters(id) ON DELETE SET NULL,
    recorded_by                 UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_student_mutations_date ON student_mutations (mutation_date DESC, mutation_type);
CREATE INDEX idx_student_mutations_student ON student_mutations (student_profile_id);
