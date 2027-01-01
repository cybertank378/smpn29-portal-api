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
