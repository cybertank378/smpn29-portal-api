package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/domain"
)

type memQueue struct {
	mu     sync.Mutex
	queues map[string][][]byte
}

func newMemQueue() *memQueue {
	return &memQueue{queues: make(map[string][][]byte)}
}

func (q *memQueue) Push(_ context.Context, queue string, raw []byte) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.queues[queue] = append(q.queues[queue], raw)
	return nil
}

func (q *memQueue) Pop(_ context.Context, queue string) ([]byte, bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := q.queues[queue]
	if len(items) == 0 {
		return nil, false, nil
	}
	first := items[0]
	q.queues[queue] = items[1:]
	return first, true, nil
}

type fakeBatchWriter struct {
	batches int
	total   int
	err     error
}

func (w *fakeBatchWriter) WriteBatch(_ context.Context, scans []domain.AttendanceScan) error {
	if w.err != nil {
		return w.err
	}
	w.batches++
	w.total += len(scans)
	return nil
}

func TestAttendanceWorkerBatchAndDLQ(t *testing.T) {
	silentLog := slog.New(slog.NewTextHandler(io.Discard, nil))

	// 1. Sukses flush batch
	q := newMemQueue()
	writer := &fakeBatchWriter{}
	for range 5 {
		b, _ := json.Marshal(domain.AttendanceScan{
			StudentID: "s-1",
			Timestamp: time.Now(),
			Method:    "QR",
			DeviceID:  "gate-1",
		})
		_ = q.Push(context.Background(), domain.AttendanceBurstQueue, b)
	}
	worker := NewAttendanceWorker(q, writer, 3, time.Second, silentLog)
	if n := worker.FlushOnce(context.Background()); n != 3 {
		t.Fatalf("diharapkan batch pertama 3 item, dapat %d", n)
	}
	if n := worker.FlushOnce(context.Background()); n != 2 {
		t.Fatalf("diharapkan batch kedua 2 item, dapat %d", n)
	}
	if writer.total != 5 || writer.batches != 2 {
		t.Fatalf("total=%d batches=%d tidak sesuai", writer.total, writer.batches)
	}

	// 2. Gagal write -> item dipindahkan ke DLQ
	qFail := newMemQueue()
	b, _ := json.Marshal(domain.AttendanceScan{StudentID: "s-2", Timestamp: time.Now(), Method: "RFID", DeviceID: "gate-2"})
	_ = qFail.Push(context.Background(), domain.AttendanceBurstQueue, b)
	failWorker := NewAttendanceWorker(qFail, &fakeBatchWriter{err: errors.New("db error")}, 10, time.Second, silentLog)
	if n := failWorker.FlushOnce(context.Background()); n != 0 {
		t.Fatalf("diharapkan 0 berhasil saat writer error, dapat %d", n)
	}
	if len(qFail.queues[domain.AttendanceDLQ]) != 1 {
		t.Fatalf("diharapkan 1 item di DLQ, dapat %d", len(qFail.queues[domain.AttendanceDLQ]))
	}
}

type fakeParentLookup struct {
	ids []string
}

func (f fakeParentLookup) FindParentUserIDs(_ context.Context, _ string) ([]string, error) {
	return f.ids, nil
}

func TestAttendanceAndLeaveParentNotifications(t *testing.T) {
	silentLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	q := newMemQueue()
	writer := &fakeBatchWriter{}
	parents := fakeParentLookup{ids: []string{"parent-1", "parent-2"}}

	scanBytes, _ := json.Marshal(domain.AttendanceScan{
		StudentID: "student-1",
		Timestamp: time.Now(),
		Method:    "QR",
		DeviceID:  "gate-1",
		Status:    "LATE",
	})
	_ = q.Push(context.Background(), domain.AttendanceBurstQueue, scanBytes)

	w := NewAttendanceWorker(q, writer, 10, time.Second, silentLog)
	w.SetParentLookup(parents)
	if n := w.FlushOnce(context.Background()); n != 1 {
		t.Fatalf("diharapkan 1 scan terproses, dapat %d", n)
	}

	if err := EnqueueLeaveDecisionNotification(context.Background(), q, parents, "leave-1", "student-1", "APPROVED"); err != nil {
		t.Fatalf("gagal enqueue notifikasi izin: %v", err)
	}

	if len(q.queues[domain.AsyncJobsQueue]) != 2 {
		t.Fatalf("diharapkan 2 job di queue:jobs:async, dapat %d", len(q.queues[domain.AsyncJobsQueue]))
	}

	var attJob, leaveJob domain.AsyncJob
	_ = json.Unmarshal(q.queues[domain.AsyncJobsQueue][0], &attJob)
	_ = json.Unmarshal(q.queues[domain.AsyncJobsQueue][1], &leaveJob)

	if attJob.Type != domain.JobNotifyBroadcast || attJob.Payload["category"] != "ATTENDANCE" {
		t.Fatalf("job presensi tidak sesuai: %+v", attJob)
	}
	if _, ok := attJob.Payload["parentUserIds"]; !ok {
		t.Fatalf("payload presensi harus menyertakan parentUserIds: %+v", attJob.Payload)
	}
	if leaveJob.Type != domain.JobNotifyBroadcast || leaveJob.Payload["category"] != "LEAVE" {
		t.Fatalf("job izin tidak sesuai: %+v", leaveJob)
	}
	if _, ok := leaveJob.Payload["parentUserIds"]; !ok {
		t.Fatalf("payload izin harus menyertakan parentUserIds: %+v", leaveJob.Payload)
	}
}
