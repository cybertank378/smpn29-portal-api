# KNOWN_ISSUES.md (`smpn29-portal-api`)

- **[MITIGATED]** Mapping IP worker Docker (`172.22.0.x`) untuk `moodle_upstream.log` kini dibaca dinamis dari ENV `MOODLE_WORKER_MAP` / `WORKER_IP_MAP` (mendukung pemisah `=` maupun `:`), sehingga tidak memerlukan perubahan kode saat container di-recreate.
