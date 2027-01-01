# RULES.md (`smpn29-portal-api`)

- Selalu periksa error return di Go (jangan diabaikan dengan `_` untuk operasi I/O/DB).
- Wajib menggunakan parameterized query di `pgxpool` (cegah SQL Injection).
- Gunakan Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`, `ci:`).
