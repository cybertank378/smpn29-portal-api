# PRODUCTION_DEPLOYMENT_RULES.md (`smpn29-portal-api`)

1. Seluruh secret wajib dari Environment Variables / Dokploy (dilarang commit `.env`).
2. Mount `moodle_upstream.log` sebagai *read-only* (`:ro`) + aktifkan `logrotate` harian.
3. Aktifkan *rate limiting* per IP/User pada endpoint login dan mutasi.
4. Uji beban **k6** wajib dijalankan dari mesin terpisah.
