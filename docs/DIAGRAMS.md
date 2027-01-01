# Sequence Diagram & Fishbone Diagram (`smpn29-portal-api`)

Dokumen ini melengkapi [ERD.md](./ERD.md) dengan alur interaksi utama (*Sequence Diagram*) dan analisis akar masalah (*Fishbone / Ishikawa Diagram*).

---

## 1. Sequence Diagrams

### 1.1 Login SSO OIDC, JWT Bearer Token & Akses API Privat

```mermaid
sequenceDiagram
    actor User as Browser / smpn29-portal-web
    participant GW as Gateway (:8080)
    participant Auth as auth-service (:8081)
    participant Redis as Redis
    participant IdP as SSO OIDC IdP
    participant DB as PgBouncer + PostgreSQL

    User->>GW: GET /api/v1/auth/login
    GW->>Auth: Proxy request
    Auth->>Redis: SET auth:oidc:state:<state> (TTL 5m)
    Auth-->>User: 302 Redirect ke sso.smpn29jkt.sch.id

    User->>IdP: Login pengguna
    IdP-->>User: 302 Callback ?state=...&code=...

    User->>GW: GET /api/v1/auth/callback?state=...&code=...
    GW->>Auth: Proxy request
    Auth->>Redis: GETDEL auth:oidc:state:<state> (CSRF check)
    Auth->>IdP: POST /token & GET /userinfo
    IdP-->>Auth: Profil OIDC (sub, username, email, name)
    Auth->>DB: Upsert users + load user_roles & scope_class_id
    Auth->>DB: INSERT audit_logs (AUTH_LOGIN_SSO)
    Auth-->>User: 200 JSON { accessToken, tokenType: "Bearer", expiresIn, user }

    User->>GW: GET /api/v1/auth/me (Authorization: Bearer <JWT>)
    GW->>Auth: Proxy + teruskan Authorization & X-Request-ID
    Auth->>Redis: EXISTS auth:revoked:<jti>
    Auth-->>User: 200 JSON AuthUser

    User->>GW: POST /api/v1/auth/logout (Authorization: Bearer <JWT>)
    GW->>Auth: Proxy
    Auth->>Redis: SET auth:revoked:<jti> (sisa TTL token)
    Auth->>DB: INSERT audit_logs (AUTH_LOGOUT)
    Auth-->>User: 200 JSON Berhasil keluar
```

### 1.2 Integrasi Dua Arah Moodle LMS/CBT (User/Kelas & Nilai Mentah)

```mermaid
sequenceDiagram
    participant Moodle as Moodle 5.3 LMS/CBT
    participant GW as Gateway (:8080)
    participant Auth as auth-service (:8081)
    participant Acad as academic-service (:8082)
    participant Redis as Redis (SWR Cache)
    participant DB as PgBouncer + PostgreSQL

    Note over Moodle,Auth: Arah 1: Moodle menarik user, role & kelas/cohort dari Go
    Moodle->>GW: GET /api/v1/auth/moodle/users (Bearer MOODLE_SYNC_TOKEN)
    GW->>Auth: Proxy
    Auth->>DB: SELECT users + student/staff_profiles + classes + roles
    Auth-->>Moodle: 200 JSON { idNumber, moodleRole, class, cohortIdNumber }

    Note over Acad,Moodle: Arah 2: Go menarik nilai mentah ujian (tanpa pengolahan bobot)
    Acad->>Redis: GET academic:moodle:grades
    alt Cache Fresh (< 5m)
        Redis-->>Acad: Data nilai (cache: hit)
    else Cache Stale (5m - 15m)
        Redis-->>Acad: Data nilai lama (cache: stale)
        Acad->>Redis: SETNX lock refresh (anti thundering herd)
        Acad-->>Moodle: Background refresh gradereport_user_get_grade_items
    else Cache Miss
        Acad->>Moodle: GET REST Web Service (timeout 5s)
        Moodle-->>Acad: JSON graderaw
        Acad->>Redis: SET cache (TTL 15m)
    end
    Acad->>DB: pgx.Batch INSERT/UPDATE exam_grades (PTS/UTS/PAS/PAT/UAS)
```

### 1.3 Burst Presensi Pagi & Dead-Letter Queue (DLQ)

```mermaid
sequenceDiagram
    participant Gate as Mesin QR / RFID
    participant GW as Gateway (:8080)
    participant Worker as worker-service (:8084)
    participant Redis as Redis Queue
    participant DB as PgBouncer + PostgreSQL

    Gate->>GW: POST /api/v1/attendance/scan (Bearer JWT)
    GW->>Worker: Proxy
    Worker->>Redis: RPUSH queue:attendance:burst
    Worker-->>Gate: 202 Accepted { queued: true }

    loop Tiap 100 item atau 2 detik
        Worker->>Redis: LPOP batch (maks 100)
        Worker->>DB: pgx.Batch INSERT attendances (ON CONFLICT DO NOTHING)
        alt Gagal simpan DB
            Worker->>Redis: RPUSH queue:attendance:dlq
        end
    end
```

### 1.4 Streaming Dokumen Privat Cloudflare R2

```mermaid
sequenceDiagram
    actor Client as Browser / Client
    participant GW as Gateway (:8080)
    participant Ops as ops-service (:8083)
    participant DB as PgBouncer + PostgreSQL
    participant R2 as Cloudflare R2

    Client->>GW: GET /api/v1/files/:id (Authorization: Bearer <JWT>)
    GW->>Ops: Streaming Proxy (FlushInterval -1)
    Ops->>DB: FindFileMetadata (teaching_documents / report_cards / letters)
    Ops->>Ops: Verifikasi RBAC & kepemilikan dokumen (CanReadFile)
    alt Tidak berhak
        Ops-->>Client: 403 Forbidden
    else Berhak
        Ops->>R2: GetObject(objectKey)
        R2-->>Ops: Stream bytes
        Ops-->>Client: 200 Stream (Cache-Control: private, no-store)
    end
```

---

## 2. Fishbone (Ishikawa) Diagram — Mitigasi Risiko Gangguan Portal & CBT

```mermaid
flowchart LR
    subgraph INFRA["Infrastruktur & Container"]
        I1["Image besar / lambat deploy<br/>→ Multi-stage alpine + non-root"]
        I2["IP worker Docker berubah<br/>→ Dynamic MOODLE_WORKER_MAP"]
        I3["Log Nginx > 500 MB makan RAM<br/>→ Reverse stream reader 64 KiB (:ro)"]
    end

    subgraph DB["Database & Pooling"]
        D1["Koneksi DB penuh saat burst<br/>→ PgBouncer mode transaction"]
        D2["Query EWS lambat (N+1)<br/>→ CTE agregasi + LEFT JOIN"]
        D3["Koneksi macet / nyangkut<br/>→ ConnectTimeout + HealthCheck 30s"]
    end

    subgraph MOODLE["Integrasi Moodle 5.3"]
        M1["Thundering herd saat ujian<br/>→ Redis SWR 5-15m + lock SETNX"]
        M2["Upstream timeout / 5xx<br/>→ HTTP client timeout 5s"]
    end

    subgraph SEC["Keamanan & OWASP/ISO 27001"]
        S1["Bypass akses / data BK bocor<br/>→ RBAC ketat + Bearer JWT + jti revoke"]
        S2["Upload file berbahaya / header inject<br/>→ Magic-byte sniff + mime.FormatMediaType"]
        S3["Spam & CSV formula injection<br/>→ Rate limit + batas karakter + csvutil"]
        S4["Security headers & CVE<br/>→ Helmet + BodyLimit + govulncheck CI"]
    end

    I1 --> SPINE1[" "]
    I2 --> SPINE1
    I3 --> SPINE1
    D1 --> SPINE2[" "]
    D2 --> SPINE2
    D3 --> SPINE2
    M1 --> SPINE3[" "]
    M2 --> SPINE3
    S1 --> SPINE4[" "]
    S2 --> SPINE4
    S3 --> SPINE4
    S4 --> SPINE4

    SPINE1 --> MAIN["Stabilitas, Keamanan &<br/>Performa smpn29-portal-api"]
    SPINE2 --> MAIN
    SPINE3 --> MAIN
    SPINE4 --> MAIN
```
