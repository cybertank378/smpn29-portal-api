package usecase

import (
	"context"
	"encoding/json"
	"log/slog"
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
	batchSize     int
	flushInterval time.Duration
	log           *slog.Logger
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
	return len(scans)
}
