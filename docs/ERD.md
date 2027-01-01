# ERD Lengkap — Semua Entitas & Atribut (`smpn29-portal-api`)

Dihasilkan langsung dari migrasi PostgreSQL `000001`–`000007` (**37 tabel lengkap dengan seluruh kolom, tipe data, PK/FK/UK, dan relasi**).

```mermaid
erDiagram
    users ||--o{ user_roles : "user_id"
    roles ||--o{ user_roles : "role_id"
    users ||--o{ student_profiles : "user_id"
    users ||--o{ parent_student_links : "parent_user_id"
    student_profiles ||--o{ parent_student_links : "student_profile_id"
    users ||--o{ staff_profiles : "user_id"
    users ||--o{ classes : "homeroom_teacher_id"
    classes ||--o{ schedules : "class_id"
    subjects ||--o{ schedules : "subject_id"
    users ||--o{ schedules : "teacher_id"
    schedules ||--o{ lesson_journals : "schedule_id"
    users ||--o{ lesson_journals : "teacher_id"
    student_profiles ||--o{ attendances : "student_profile_id"
    classes ||--o{ attendances : "class_id"
    users ||--o{ attendances : "recorded_by"
    student_profiles ||--o{ leave_requests : "student_profile_id"
    users ||--o{ leave_requests : "requested_by"
    users ||--o{ leave_requests : "reviewed_by"
    student_profiles ||--o{ discipline_points : "student_profile_id"
    users ||--o{ discipline_points : "recorded_by"
    users ||--o{ extracurriculars : "advisor_id"
    extracurriculars ||--o{ extracurricular_members : "extracurricular_id"
    student_profiles ||--o{ extracurricular_members : "student_profile_id"
    users ||--o{ teaching_documents : "teacher_id"
    subjects ||--o{ teaching_documents : "subject_id"
    users ||--o{ teaching_documents : "reviewed_by"
    student_profiles ||--o{ report_cards : "student_profile_id"
    classes ||--o{ report_cards : "class_id"
    users ||--o{ report_cards : "generated_by"
    student_profiles ||--o{ counseling_logs : "student_profile_id"
    users ||--o{ counseling_logs : "counselor_id"
    users ||--o{ letters : "signer_user_id"
    users ||--o{ letters : "created_by"
    users ||--o{ approval_requests : "requested_by"
    users ||--o{ approval_requests : "approver_id"
    assets ||--o{ facility_tickets : "asset_id"
    users ||--o{ facility_tickets : "reported_by"
    users ||--o{ facility_tickets : "assigned_to"
    users ||--o{ room_bookings : "booked_by"
    users ||--o{ room_bookings : "approved_by"
    library_books ||--o{ library_loans : "book_id"
    users ||--o{ library_loans : "borrower_user_id"
    users ||--o{ library_loans : "processed_by"
    users ||--o{ articles : "author_id"
    users ||--o{ announcements : "created_by"
    users ||--o{ public_feedbacks : "handled_by"
    users ||--o{ audit_logs : "actor_id"
    student_profiles ||--o{ exam_grades : "student_profile_id"
    subjects ||--o{ exam_grades : "subject_id"
    classes ||--o{ exam_grades : "class_id"
    users ||--o{ exam_grades : "recorded_by"
    student_profiles ||--o{ student_achievements : "student_profile_id"
    users ||--o{ student_achievements : "recorded_by"
    student_profiles ||--o{ counseling_referrals : "student_profile_id"
    users ||--o{ counseling_referrals : "referred_by"
    users ||--o{ supervision_records : "teacher_id"
    users ||--o{ supervision_records : "supervisor_id"
    users ||--o{ lab_usage_logs : "teacher_id"
    classes ||--o{ lab_usage_logs : "class_id"
    classes ||--o{ user_roles : "scope_class_id"
    classes ||--o{ student_profiles : "current_class_id"

    users {
        UUID id PK
        VARCHAR_255_ sso_sub UK
        VARCHAR_100_ username UK
        VARCHAR_255_ email UK
        VARCHAR_255_ full_name
        BOOLEAN is_active
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    roles {
        UUID id PK
        VARCHAR_64_ code UK
        VARCHAR_128_ name
        TEXT description
        TIMESTAMPTZ created_at
    }
    user_roles {
        UUID id PK
        UUID user_id FK
        UUID role_id FK
        UUID scope_class_id
        TIMESTAMPTZ assigned_at
    }
    student_profiles {
        UUID id PK
        UUID user_id FK,UK
        VARCHAR_32_ nis UK
        VARCHAR_20_ nisn UK
        VARCHAR_16_ gender
        VARCHAR_100_ birth_place
        DATE birth_date
        TEXT address
        VARCHAR_32_ phone
        UUID current_class_id
        SMALLINT enrollment_year
        VARCHAR_24_ status
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    parent_student_links {
        UUID id PK
        UUID parent_user_id FK
        UUID student_profile_id FK
        VARCHAR_32_ relationship
        BOOLEAN is_primary
        TIMESTAMPTZ created_at
    }
    staff_profiles {
        UUID id PK
        UUID user_id FK,UK
        VARCHAR_32_ nip UK
        VARCHAR_32_ nuptk UK
        VARCHAR_32_ employment_status
        VARCHAR_128_ position_title
        VARCHAR_32_ phone
        DATE joined_at
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    classes {
        UUID id PK
        VARCHAR_32_ name
        SMALLINT grade_level
        VARCHAR_16_ academic_year
        UUID homeroom_teacher_id FK
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    subjects {
        UUID id PK
        VARCHAR_32_ code UK
        VARCHAR_128_ name
        VARCHAR_64_ group_name
        BOOLEAN is_active
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    schedules {
        UUID id PK
        VARCHAR_16_ academic_year
        SMALLINT semester
        UUID class_id FK
        UUID subject_id FK
        UUID teacher_id FK
        VARCHAR_64_ room_name
        SMALLINT day_of_week
        TIME start_time
        TIME end_time
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    lesson_journals {
        UUID id PK
        UUID schedule_id FK
        UUID teacher_id FK
        DATE lesson_date
        VARCHAR_255_ topic
        TEXT notes
        SMALLINT absent_count
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    attendances {
        UUID id PK
        UUID student_profile_id FK
        UUID class_id FK
        DATE date
        VARCHAR_16_ status
        TIMESTAMPTZ check_in_at
        TIMESTAMPTZ check_out_at
        VARCHAR_24_ source
        UUID recorded_by FK
        TEXT notes
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    leave_requests {
        UUID id PK
        UUID student_profile_id FK
        UUID requested_by FK
        DATE start_date
        DATE end_date
        VARCHAR_16_ reason_type
        TEXT reason_detail
        VARCHAR_512_ attachment_key
        VARCHAR_16_ status
        UUID reviewed_by FK
        TIMESTAMPTZ reviewed_at
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    discipline_points {
        UUID id PK
        UUID student_profile_id FK
        VARCHAR_16_ point_type
        VARCHAR_64_ category
        INTEGER points
        TEXT description
        DATE occurred_on
        UUID recorded_by FK
        TIMESTAMPTZ created_at
    }
    extracurriculars {
        UUID id PK
        VARCHAR_128_ name UK
        UUID advisor_id FK
        VARCHAR_255_ schedule
        BOOLEAN is_active
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    extracurricular_members {
        UUID id PK
        UUID extracurricular_id FK
        UUID student_profile_id FK
        VARCHAR_16_ academic_year
        VARCHAR_32_ member_role
        TIMESTAMPTZ joined_at
    }
    teaching_documents {
        UUID id PK
        UUID teacher_id FK
        UUID subject_id FK
        SMALLINT grade_level
        VARCHAR_16_ academic_year
        SMALLINT semester
        VARCHAR_32_ doc_type
        VARCHAR_255_ title
        VARCHAR_512_ file_key
        VARCHAR_128_ mime_type
        BIGINT file_size
        VARCHAR_16_ status
        UUID reviewed_by FK
        TIMESTAMPTZ reviewed_at
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    report_cards {
        UUID id PK
        UUID student_profile_id FK
        UUID class_id FK
        VARCHAR_16_ academic_year
        SMALLINT semester
        VARCHAR_512_ file_key
        BOOLEAN is_published
        TIMESTAMPTZ published_at
        UUID generated_by FK
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    counseling_logs {
        UUID id PK
        UUID student_profile_id FK
        UUID counselor_id FK
        DATE session_date
        VARCHAR_64_ category
        VARCHAR_16_ risk_level
        TEXT summary
        TEXT action_plan
        DATE follow_up_date
        BOOLEAN is_confidential
        VARCHAR_16_ status
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    letters {
        UUID id PK
        BIGINT seq_number
        VARCHAR_100_ letter_number UK
        VARCHAR_128_ qr_token UK
        VARCHAR_32_ category
        VARCHAR_255_ subject
        VARCHAR_255_ recipient
        UUID signer_user_id FK
        UUID created_by FK
        VARCHAR_512_ file_key
        VARCHAR_16_ status
        TIMESTAMPTZ issued_at
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    approval_requests {
        UUID id PK
        VARCHAR_64_ entity_type
        UUID entity_id
        UUID requested_by FK
        UUID approver_id FK
        VARCHAR_255_ title
        TEXT notes
        VARCHAR_16_ status
        TEXT decision_notes
        TIMESTAMPTZ decided_at
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    assets {
        UUID id PK
        VARCHAR_64_ asset_code UK
        VARCHAR_255_ name
        VARCHAR_64_ category
        VARCHAR_128_ location
        VARCHAR_24_ condition
        DATE acquired_at
        TEXT notes
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    facility_tickets {
        UUID id PK
        VARCHAR_32_ ticket_code UK
        UUID asset_id FK
        UUID reported_by FK
        UUID assigned_to FK
        VARCHAR_128_ location
        VARCHAR_255_ title
        TEXT description
        VARCHAR_16_ priority
        VARCHAR_16_ status
        VARCHAR_512_ photo_key
        TIMESTAMPTZ resolved_at
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    room_bookings {
        UUID id PK
        VARCHAR_128_ room_name
        UUID booked_by FK
        VARCHAR_255_ purpose
        TIMESTAMPTZ start_at
        TIMESTAMPTZ end_at
        VARCHAR_16_ status
        UUID approved_by FK
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    library_books {
        UUID id PK
        VARCHAR_32_ isbn UK
        VARCHAR_255_ title
        VARCHAR_255_ author
        VARCHAR_255_ publisher
        SMALLINT publication_year
        VARCHAR_64_ category
        VARCHAR_64_ shelf_location
        INTEGER total_copies
        INTEGER available_copies
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    library_loans {
        UUID id PK
        UUID book_id FK
        UUID borrower_user_id FK
        UUID processed_by FK
        TIMESTAMPTZ borrowed_at
        TIMESTAMPTZ due_at
        TIMESTAMPTZ returned_at
        VARCHAR_16_ status
        INTEGER fine_amount
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    articles {
        UUID id PK
        VARCHAR_255_ slug UK
        VARCHAR_255_ title
        TEXT excerpt
        TEXT content
        VARCHAR_512_ cover_image_key
        VARCHAR_64_ category
        UUID author_id FK
        VARCHAR_16_ status
        TIMESTAMPTZ published_at
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    hero_banners {
        UUID id PK
        VARCHAR_255_ title
        TEXT subtitle
        VARCHAR_512_ image_key
        VARCHAR_64_ cta_label
        VARCHAR_512_ cta_url
        SMALLINT display_order
        BOOLEAN is_active
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    announcements {
        UUID id PK
        VARCHAR_255_ title
        TEXT content
        VARCHAR_32_ target_audience
        BOOLEAN is_pinned
        TIMESTAMPTZ starts_at
        TIMESTAMPTZ ends_at
        UUID created_by FK
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    public_feedbacks {
        UUID id PK
        VARCHAR_128_ sender_name
        VARCHAR_255_ sender_email
        VARCHAR_32_ sender_phone
        VARCHAR_32_ category
        VARCHAR_255_ subject
        TEXT message
        VARCHAR_16_ status
        UUID handled_by FK
        TEXT response_note
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    alumni_records {
        UUID id PK
        VARCHAR_255_ full_name
        VARCHAR_20_ nisn
        SMALLINT graduation_year
        VARCHAR_255_ current_school
        VARCHAR_255_ occupation
        VARCHAR_255_ email
        VARCHAR_32_ phone
        BOOLEAN is_verified
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    audit_logs {
        BIGSERIAL id PK
        UUID actor_id FK
        VARCHAR_64_ action
        VARCHAR_64_ entity_type
        VARCHAR_128_ entity_id
        INET ip_address
        TEXT user_agent
        JSONB metadata
        TIMESTAMPTZ created_at
    }
    exam_grades {
        UUID id PK
        UUID student_profile_id FK
        UUID subject_id FK
        UUID class_id FK
        VARCHAR_16_ academic_year
        SMALLINT semester
        VARCHAR_16_ exam_type
        NUMERIC_5_2_ score
        TEXT notes
        UUID recorded_by FK
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    student_achievements {
        UUID id PK
        UUID student_profile_id FK
        VARCHAR_255_ title
        VARCHAR_24_ level
        VARCHAR_64_ rank_label
        VARCHAR_255_ organizer
        DATE event_date
        VARCHAR_512_ certificate_key
        UUID recorded_by FK
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    ppdb_mpls_records {
        UUID id PK
        VARCHAR_255_ full_name
        VARCHAR_20_ nisn
        VARCHAR_16_ program_type
        VARCHAR_16_ academic_year
        VARCHAR_64_ group_name
        VARCHAR_16_ status
        TEXT notes
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    counseling_referrals {
        UUID id PK
        UUID student_profile_id FK
        UUID referred_by FK
        TEXT reason
        VARCHAR_16_ urgency
        VARCHAR_16_ status
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    supervision_records {
        UUID id PK
        UUID teacher_id FK
        UUID supervisor_id FK
        VARCHAR_16_ academic_year
        SMALLINT semester
        VARCHAR_32_ supervision_type
        DATE visit_date
        NUMERIC_5_2_ score
        TEXT notes
        VARCHAR_16_ status
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    lab_usage_logs {
        UUID id PK
        VARCHAR_128_ lab_name
        UUID teacher_id FK
        UUID class_id FK
        VARCHAR_255_ purpose
        TIMESTAMPTZ started_at
        TIMESTAMPTZ ended_at
        TEXT notes
        TIMESTAMPTZ created_at
    }
```
