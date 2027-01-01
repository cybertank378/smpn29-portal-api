# STANDING_RULES.md (`smpn29-portal-api`)

- Jangan pernah memanggil Moodle REST API tanpa lapisan Redis cache *stale-while-revalidate*.
- Jangan pernah menaruh kredensial database Moodle di dalam pool database Portal.
