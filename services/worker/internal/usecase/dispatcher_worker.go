package usecase

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/domain"
)

const maxJobAttempts = 3

// JobHandlerFunc menangani satu job asinkron dari antrean Redis.
type JobHandlerFunc func(ctx context.Context, job domain.AsyncJob) error

// JobHandlers memungkinkan penyuntikan implementasi provider eksternal
// (WhatsApp/Email, Moodle Cohort Sync, PDF e-Rapor → R2) tanpa mengubah mekanisme retry/DLQ.
type JobHandlers struct {
	Notify           JobHandlerFunc
	SyncCohort       JobHandlerFunc
	GenerateRaporPDF JobHandlerFunc
}

// DispatcherWorker menjalankan pool goroutine untuk antrean job asinkron dengan retry eksponensial + DLQ.
type DispatcherWorker struct {
	queue       domain.QueueStore
	concurrency int
	log         *slog.Logger
	handlers    JobHandlers
}

// SetHandlers mendaftarkan handler provider eksternal pada DispatcherWorker.
func (d *DispatcherWorker) SetHandlers(h JobHandlers) {
	d.handlers = h
}

// NewDispatcherWorker membuat instance DispatcherWorker baru.
func NewDispatcherWorker(queue domain.QueueStore, concurrency int, log *slog.Logger) *DispatcherWorker {
	if concurrency <= 0 {
		concurrency = 2
	}
	if log == nil {
		log = slog.Default()
	}
	return &DispatcherWorker{
		queue:       queue,
		concurrency: concurrency,
		log:         log,
	}
}

// Run menjalankan worker pool goroutine sampai ctx dibatalkan.
func (d *DispatcherWorker) Run(ctx context.Context) {
	d.log.Info("async dispatcher pool berjalan",
		slog.String("queue", domain.AsyncJobsQueue),
		slog.Int("concurrency", d.concurrency),
	)
	var wg sync.WaitGroup
	for i := range d.concurrency {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			d.loop(ctx, workerID)
		}(i + 1)
	}
	wg.Wait()
	d.log.Info("async dispatcher pool berhenti dengan aman")
}

func (d *DispatcherWorker) loop(ctx context.Context, workerID int) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.processOne(ctx, workerID)
		}
	}
}

func (d *DispatcherWorker) processOne(ctx context.Context, workerID int) {
	raw, found, err := d.queue.Pop(ctx, domain.AsyncJobsQueue)
	if err != nil || !found {
		return
	}

	var job domain.AsyncJob
	if jsonErr := json.Unmarshal(raw, &job); jsonErr != nil {
		d.log.Warn("payload async job tidak valid, dikirim ke DLQ", slog.Any("error", jsonErr))
		if dlqErr := d.queue.Push(ctx, domain.AsyncJobsDLQ, raw); dlqErr != nil {
			d.log.Error("gagal mengirim async job rusak ke DLQ", slog.Any("error", dlqErr))
		}
		return
	}

	if err := d.dispatch(ctx, workerID, job); err != nil {
		job.Attempts++
		encoded, marshalErr := json.Marshal(job)
		if marshalErr != nil {
			return
		}
		if job.Attempts >= maxJobAttempts {
			d.log.Error("job mencapai batas retry, dikirim ke DLQ", slog.String("type", job.Type), slog.Int("attempts", job.Attempts))
			if dlqErr := d.queue.Push(ctx, domain.AsyncJobsDLQ, encoded); dlqErr != nil {
				d.log.Error("gagal mengirim job ke DLQ", slog.Any("error", dlqErr))
			}
			return
		}
		backoff := time.Duration(1<<(job.Attempts-1)) * 200 * time.Millisecond
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
			if pushErr := d.queue.Push(ctx, domain.AsyncJobsQueue, encoded); pushErr != nil {
				d.log.Error("gagal mengantrekan ulang job retry", slog.Any("error", pushErr))
			}
		}
	}
}

func (d *DispatcherWorker) dispatch(ctx context.Context, workerID int, job domain.AsyncJob) error {
	switch job.Type {
	case domain.JobNotifyBroadcast:
		if d.handlers.Notify != nil {
			return d.handlers.Notify(ctx, job)
		}
		d.log.Info("menangani NOTIFY_BROADCAST (provider belum dikonfigurasi)", slog.Int("worker", workerID), slog.String("id", job.ID))
	case domain.JobSyncMoodleCohort:
		if d.handlers.SyncCohort != nil {
			return d.handlers.SyncCohort(ctx, job)
		}
		d.log.Info("menangani SYNC_MOODLE_COHORT (provider belum dikonfigurasi)", slog.Int("worker", workerID), slog.String("id", job.ID))
	case domain.JobGenerateRaporPDF:
		if d.handlers.GenerateRaporPDF != nil {
			return d.handlers.GenerateRaporPDF(ctx, job)
		}
		d.log.Info("menangani GENERATE_RAPOR_PDF (provider belum dikonfigurasi)", slog.Int("worker", workerID), slog.String("id", job.ID))
	default:
		d.log.Warn("jenis async job tidak dikenal", slog.String("type", job.Type), slog.String("id", job.ID))
	}
	return nil
}
