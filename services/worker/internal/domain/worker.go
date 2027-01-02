package domain

import (
	"context"
	"time"
)

const (
	// AttendanceBurstQueue adalah antrean Redis untuk burst scan presensi pagi.
	AttendanceBurstQueue = "queue:attendance:burst"
	// AttendanceDLQ adalah dead-letter queue untuk scan presensi yang gagal disimpan.
	AttendanceDLQ = "queue:attendance:dlq"
	// AsyncJobsQueue adalah antrean Redis untuk background dispatcher.
	AsyncJobsQueue = "queue:jobs:async"
	// AsyncJobsDLQ adalah dead-letter queue untuk job asinkron yang gagal setelah retry.
	AsyncJobsDLQ = "queue:jobs:dlq"

	JobNotifyBroadcast   = "NOTIFY_BROADCAST"
	JobSyncMoodleCohort  = "SYNC_MOODLE_COHORT"
	JobGenerateRaporPDF  = "GENERATE_RAPOR_PDF"
)

// AttendanceScan merepresentasikan satu scan presensi dari mesin QR/RFID.
type AttendanceScan struct {
	StudentID string    `json:"studentId"`
	NISN      string    `json:"nisn,omitempty"`
	Timestamp time.Time `json:"timestamp"`
	Method    string    `json:"method"`
	DeviceID  string    `json:"deviceId"`
	Status    string    `json:"status,omitempty"`
}

// AsyncJob merepresentasikan payload pekerjaan latar belakang pada queue:jobs:async.
type AsyncJob struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Payload  map[string]any `json:"payload"`
	Attempts int            `json:"attempts"`
}

// QueueStore adalah kontrak antrean Redis tanpa impor go-redis di domain.
type QueueStore interface {
	Push(ctx context.Context, queue string, raw []byte) error
	Pop(ctx context.Context, queue string) ([]byte, bool, error)
}

// AttendanceBatchWriter menyimpan satu batch scan presensi ke penyimpanan persisten.
type AttendanceBatchWriter interface {
	WriteBatch(ctx context.Context, scans []AttendanceScan) error
}

// ParentLookup mencari user_id orang tua yang tertaut pada siswa di parent_student_links.
type ParentLookup interface {
	FindParentUserIDs(ctx context.Context, studentProfileID string) ([]string, error)
}
