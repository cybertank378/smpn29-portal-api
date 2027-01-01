# MEMORY.md (`smpn29-portal-api`)

- Cookie Domain wajib `.smpn29jkt.sch.id` dan CORS mengizinkan `https://www.smpn29jkt.sch.id` & `https://smpn29jkt.sch.id`.
- Moodle 5.3 tetap wajib menggunakan PgBouncer mode `session` (terpisah dari pool `transaction` milik Go API).
