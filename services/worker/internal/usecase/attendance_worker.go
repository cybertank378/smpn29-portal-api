package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/domain"
)

const (
	defaultBatchSize     = 100
	defaultFlushInterval = 2 * time.Second
)

// AttendanceWorker mengonsumsi batch scan presensi dari Redis dan menulisnya ke PostgreSQL.
type AttendanceWorker struct {
	queue         domain.QueueStore
	writer        domain.AttendanceBatchWriter
	parents       domain.ParentLookup
	batchSize     int
	flushInterval time.Duration
	log           *slog.Logger
}

// SetParentLookup mengaktifkan enqueue notifikasi presensi ke orang tua melalui queue:jobs:async.
func (w *AttendanceWorker) SetParentLookup(lookup domain.ParentLookup) {
	w.parents = lookup
}

// NewAttendanceWorker membuat instance AttendanceWorker baru.
func NewAttendanceWorker(queue domain.QueueStore, writer domain.AttendanceBatchWriter, batchSize int, flushInterval time.Duration, log *slog.Logger) *AttendanceWorker {
	if batchSize <= 0 {
		batchSize = defaultBatchSize
	}
	if flushInterval <= 0 {
		flushInterval = defaultFlushInterval
	}
	if log == nil {
		log = slog.Default()
	}
	return &AttendanceWorker{
		queue:         queue,
		writer:        writer,
		batchSize:     batchSize,
		flushInterval: flushInterval,
		log:           log,
	}
}

// Run menjalankan konsumen sampai ctx dibatalkan lalu melakukan drain sisa antrean sekali.
func (w *AttendanceWorker) Run(ctx context.Context) {
	w.log.Info("attendance worker berjalan",
		slog.String("queue", domain.AttendanceBurstQueue),
		slog.Int("batchSize", w.batchSize),
	)
	ticker := time.NewTicker(w.flushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			drainCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			w.FlushOnce(drainCtx)
			cancel()
			w.log.Info("attendance worker berhenti dengan aman")
			return
		case <-ticker.C:
			w.FlushOnce(ctx)
		}
	}
}

// FlushOnce menarik hingga batchSize item dari Redis lalu menulis ke database; bila gagal, dikirim ke DLQ.
func (w *AttendanceWorker) FlushOnce(ctx context.Context) int {
	scans := make([]domain.AttendanceScan, 0, w.batchSize)
	rawItems := make([][]byte, 0, w.batchSize)

	for range w.batchSize {
		raw, found, err := w.queue.Pop(ctx, domain.AttendanceBurstQueue)
		if err != nil {
			w.log.Error("gagal membaca antrean burst presensi", slog.Any("error", err))
			break
		}
		if !found {
			break
		}
		var scan domain.AttendanceScan
		if jsonErr := json.Unmarshal(raw, &scan); jsonErr != nil {
			w.log.Warn("payload scan presensi rusak, dikirim ke DLQ", slog.Any("error", jsonErr))
			if dlqErr := w.queue.Push(ctx, domain.AttendanceDLQ, raw); dlqErr != nil {
				w.log.Error("gagal mengirim item rusak ke DLQ", slog.Any("error", dlqErr))
			}
			continue
		}
		if scan.Status == "" {
			scan.Status = "PRESENT"
		}
		scans = append(scans, scan)
		rawItems = append(rawItems, raw)
	}

	if len(scans) == 0 {
		return 0
	}

	if err := w.writer.WriteBatch(ctx, scans); err != nil {
		w.log.Error("batch insert presensi gagal, memindahkan ke DLQ", slog.Int("count", len(scans)), slog.Any("error", err))
		for _, raw := range rawItems {
			if dlqErr := w.queue.Push(ctx, domain.AttendanceDLQ, raw); dlqErr != nil {
				w.log.Error("gagal menulis ke attendance DLQ", slog.Any("error", dlqErr))
			}
		}
		return 0
	}
	w.enqueueParentNotifications(ctx, scans)
	return len(scans)
}

func (w *AttendanceWorker) enqueueParentNotifications(ctx context.Context, scans []domain.AttendanceScan) {
	if w.parents == nil || w.queue == nil {
		return
	}
	for _, s := range scans {
		status := strings.ToUpper(strings.TrimSpace(s.Status))
		if status != "PRESENT" && status != "LATE" && status != "ABSENT" {
			continue
		}
		parentIDs, err := w.parents.FindParentUserIDs(ctx, s.StudentID)
		if err != nil {
			w.log.Warn("gagal mencari parent_user_id untuk notifikasi presensi",
				slog.String("student_id", s.StudentID),
				slog.Any("error", err),
			)
			continue
		}
		if len(parentIDs) == 0 {
			continue
		}
		title, msg := formatAttendanceNotification(status, s.Timestamp)
		job := domain.AsyncJob{
			ID:   fmt.Sprintf("att-%s-%s-%s", s.StudentID, s.Timestamp.Format("20060102"), status),
			Type: domain.JobNotifyBroadcast,
			Payload: map[string]any{
				"userIds":       parentIDs,
				"parentUserIds": parentIDs,
				"title":         title,
				"message":       msg,
				"category":      "ATTENDANCE",
				"entityType":    "attendance",
				"entityId":      s.StudentID,
			},
		}
		raw, err := json.Marshal(job)
		if err != nil {
			w.log.Warn("gagal serialisasi job NOTIFY_BROADCAST presensi", slog.Any("error", err))
			continue
		}
		if err := w.queue.Push(ctx, domain.AsyncJobsQueue, raw); err != nil {
			w.log.Warn("gagal mendorong notifikasi presensi ke queue:jobs:async",
				slog.String("student_id", s.StudentID),
				slog.Any("error", err),
			)
		}
	}
}

func formatAttendanceNotification(status string, ts time.Time) (string, string) {
	dateStr := ts.Format("02-01-2006")
	timeStr := ts.Format("15:04")
	switch status {
	case "LATE":
		return "Presensi Terlambat", fmt.Sprintf("Putra/putri Anda tercatat terlambat hadir pada %s pukul %s.", dateStr, timeStr)
	case "ABSENT":
		return "Presensi Tidak Hadir", fmt.Sprintf("Putra/putri Anda tercatat tidak hadir (Alpha) pada %s.", dateStr)
	default:
		return "Presensi Hadir", fmt.Sprintf("Putra/putri Anda telah hadir di sekolah pada %s pukul %s.", dateStr, timeStr)
	}
}

// EnqueueLeaveDecisionNotification mendorong job NOTIFY_BROADCAST keputusan izin (APPROVED/REJECTED) ke queue:jobs:async.
func EnqueueLeaveDecisionNotification(
	ctx context.Context,
	queue domain.QueueStore,
	parents domain.ParentLookup,
	leaveID, studentID, decision string,
) error {
	if queue == nil || parents == nil {
		return nil
	}
	parentIDs, err := parents.FindParentUserIDs(ctx, studentID)
	if err != nil {
		return fmt.Errorf("gagal mencari orang tua siswa untuk notifikasi izin: %w", err)
	}
	if len(parentIDs) == 0 {
		return nil
	}
	dec := strings.ToUpper(strings.TrimSpace(decision))
	title := "Pembaruan Status Izin"
	msg := fmt.Sprintf("Pengajuan izin anak Anda telah diperbarui menjadi %s.", dec)
	if dec == "APPROVED" {
		title = "Izin Anak Disetujui"
		msg = "Pengajuan izin ketidakhadiran anak Anda telah disetujui oleh wali kelas."
	} else if dec == "REJECTED" {
		title = "Izin Anak Ditolak"
		msg = "Pengajuan izin ketidakhadiran anak Anda ditolak. Silakan hubungi wali kelas untuk informasi lebih lanjut."
	}
	job := domain.AsyncJob{
		ID:   fmt.Sprintf("leave-%s-%s", leaveID, dec),
		Type: domain.JobNotifyBroadcast,
		Payload: map[string]any{
			"userIds":       parentIDs,
			"parentUserIds": parentIDs,
			"title":         title,
			"message":       msg,
			"category":      "LEAVE",
			"entityType":    "leave_request",
			"entityId":      leaveID,
		},
	}
	raw, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("gagal serialisasi job NOTIFY_BROADCAST izin: %w", err)
	}
	return queue.Push(ctx, domain.AsyncJobsQueue, raw)
}
