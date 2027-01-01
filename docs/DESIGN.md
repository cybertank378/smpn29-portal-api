# DESIGN.md — Standar Desain API (`smpn29-portal-api`)

- Seluruh endpoint berawalan `/api/v1/`.
- Format respons JSON konsisten: `{ "success": true, "data": ..., "meta": ... }` dan error `{ "success": false, "error": { "code": "...", "message": "..." } }`.
- Wajib menyertakan pagination cursor/offset pada endpoint list.
