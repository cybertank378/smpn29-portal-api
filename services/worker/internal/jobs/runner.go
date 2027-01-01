package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
)

const (
	AttendanceQueueKey   = "queue:attendance:scans"
	NotificationQueueKey = "queue:notifications:outbound"
	CohortSyncQueueKey   = "queue:moodle:cohort_sync"
	ReportCardPDFQueue   = "queue:report_cards:pdf"
	defaultBatchSize     = 500
)

// AttendanceScanEvent adalah event presensi pagi dari perangkat QR/RFID.
type AttendanceScanEvent struct {
	StudentProfileID string     `json:"studentProfileId"`
	ClassID          *string    `json:"classId,omitempty"`
	Date             string     `json:"date"`
	Status           string     `json:"status"`
	CheckInAt        *time.Time `json:"checkInAt,omitempty"`
	Source           string     `json:"source"`
	Notes            *string    `json:"notes,omitempty"`
}

// NotificationJob adalah tugas pengiriman WA/Email massal.
type NotificationJob struct {
	Channel   string `json:"channel"`
	Recipient string `json:"recipient"`
	Subject   string `json:"subject,omitempty"`
	Body      string `json:"body"`
}

// CohortSyncJob adalah tugas sinkronisasi cohort Moodle.
type CohortSyncJob struct {
	ClassID  string   `json:"classId"`
	CohortID string   `json:"cohortId"`
	UserIDs  []string `json:"userIds"`
}

// ReportCardPDFJob adalah tugas pembuatan PDF e-Rapor di latar belakang.
type ReportCardPDFJob struct {
	StudentProfileID string `json:"studentProfileId"`
	ClassID          string `json:"classId"`
	AcademicYear     string `json:"academicYear"`
	Semester         int    `json:"semester"`
}

// Runner menjalankan konsumen burst presensi dan async dispatcher secara konkuren.
type Runner struct {
	pool *pgxpool.Pool
	rdb  *goredis.Client
	log  *slog.Logger
}

// NewRunner membuat instance Runner worker baru.
func NewRunner(pool *pgxpool.Pool, rdb *goredis.Client, log *slog.Logger) *Runner {
	if log == nil {
		log = slog.Default()
	}
	return &Runner{pool: pool, rdb: rdb, log: log}
}

// RunAttendanceConsumer mengumpulkan burst scan presensi pagi dari Redis lalu batch insert ke PostgreSQL.
func (r *Runner) RunAttendanceConsumer(ctx context.Context) {
	r.log.Info("attendance burst consumer aktif", slog.String("queue", AttendanceQueueKey))
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			r.log.Info("attendance burst consumer berhenti")
			return
		case <-ticker.C:
			if err := r.flushAttendanceBatch(ctx); err != nil {
				r.log.Error("gagal memproses batch presensi", slog.Any("error", err))
			}
		}
	}
}

func (r *Runner) flushAttendanceBatch(ctx context.Context) error {
	events := make([]AttendanceScanEvent, 0, defaultBatchSize)
	for range defaultBatchSize {
		item, err := r.rdb.LPop(ctx, AttendanceQueueKey).Result()
		if err != nil {
			if errors.Is(err, goredis.Nil) {
				break
			}
			return fmt.Errorf("gagal pop antrean presensi: %w", err)
		}
		var ev AttendanceScanEvent
		if jsonErr := json.Unmarshal([]byte(item), &ev); jsonErr != nil {
			r.log.Warn("mengabaikan payload presensi rusak", slog.Any("error", jsonErr))
			continue
		}
		if ev.StudentProfileID == "" || ev.Date == "" {
			continue
		}
		if ev.Status == "" {
			ev.Status = "PRESENT"
		}
		if ev.Source == "" {
			ev.Source = "WORKER_BURST"
		}
		events = append(events, ev)
	}
	if len(events) == 0 {
		return nil
	}

	qCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	batch := &pgx.Batch{}
	for _, ev := range events {
		classID := ""
		if ev.ClassID != nil {
			classID = *ev.ClassID
		}
		batch.Queue(`
			INSERT INTO attendances (student_profile_id, class_id, date, status, check_in_at, source, notes)
			VALUES ($1::uuid, NULLIF($2, '')::uuid, $3::date, $4, $5, $6, $7)
			ON CONFLICT (student_profile_id, date) DO UPDATE SET
				status      = EXCLUDED.status,
				check_in_at = COALESCE(attendances.check_in_at, EXCLUDED.check_in_at),
				source      = EXCLUDED.source,
				notes       = COALESCE(EXCLUDED.notes, attendances.notes),
				updated_at  = NOW()
		`, ev.StudentProfileID, classID, ev.Date, ev.Status, ev.CheckInAt, ev.Source, ev.Notes)
	}

	res := r.pool.SendBatch(qCtx, batch)
	defer func() {
		if closeErr := res.Close(); closeErr != nil {
			r.log.Warn("gagal menutup batch presensi", slog.Any("error", closeErr))
		}
	}()

	for range events {
		if _, err := res.Exec(); err != nil {
			return fmt.Errorf("gagal eksekusi batch presensi: %w", err)
		}
	}
	r.log.Info("batch presensi tersimpan", slog.Int("count", len(events)))
	return nil
}

// RunAsyncDispatcher memproses antrean notifikasi WA/Email, sinkronisasi cohort Moodle, dan PDF e-Rapor.
func (r *Runner) RunAsyncDispatcher(ctx context.Context) {
	r.log.Info("async dispatcher aktif",
		slog.String("notifications", NotificationQueueKey),
		slog.String("cohortSync", CohortSyncQueueKey),
		slog.String("reportCardPDF", ReportCardPDFQueue),
	)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			r.log.Info("async dispatcher berhenti")
			return
		case <-ticker.C:
			r.pollNotification(ctx)
			r.pollCohortSync(ctx)
			r.pollReportCardPDF(ctx)
		}
	}
}

func (r *Runner) pollNotification(ctx context.Context) {
	raw, err := r.rdb.LPop(ctx, NotificationQueueKey).Result()
	if err != nil {
		if !errors.Is(err, goredis.Nil) {
			r.log.Error("gagal membaca antrean notifikasi", slog.Any("error", err))
		}
		return
	}
	var job NotificationJob
	if jsonErr := json.Unmarshal([]byte(raw), &job); jsonErr != nil {
		r.log.Warn("payload notifikasi tidak valid", slog.Any("error", jsonErr))
		return
	}
	r.log.Info("dispatch notifikasi diterima", slog.String("channel", job.Channel), slog.String("recipient", job.Recipient))
}

func (r *Runner) pollCohortSync(ctx context.Context) {
	raw, err := r.rdb.LPop(ctx, CohortSyncQueueKey).Result()
	if err != nil {
		if !errors.Is(err, goredis.Nil) {
			r.log.Error("gagal membaca antrean cohort sync", slog.Any("error", err))
		}
		return
	}
	var job CohortSyncJob
	if jsonErr := json.Unmarshal([]byte(raw), &job); jsonErr != nil {
		r.log.Warn("payload cohort sync tidak valid", slog.Any("error", jsonErr))
		return
	}
	r.log.Info("dispatch cohort sync diterima", slog.String("classId", job.ClassID), slog.Int("users", len(job.UserIDs)))
}

func (r *Runner) pollReportCardPDF(ctx context.Context) {
	raw, err := r.rdb.LPop(ctx, ReportCardPDFQueue).Result()
	if err != nil {
		if !errors.Is(err, goredis.Nil) {
			r.log.Error("gagal membaca antrean PDF e-Rapor", slog.Any("error", err))
		}
		return
	}
	var job ReportCardPDFJob
	if jsonErr := json.Unmarshal([]byte(raw), &job); jsonErr != nil {
		r.log.Warn("payload PDF e-Rapor tidak valid", slog.Any("error", jsonErr))
		return
	}
	r.log.Info("dispatch PDF e-Rapor diterima",
		slog.String("studentProfileId", job.StudentProfileID),
		slog.String("academicYear", job.AcademicYear),
		slog.Int("semester", job.Semester),
	)
}
