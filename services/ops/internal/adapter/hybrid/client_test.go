package hybrid

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

type spyStorage struct {
	lastPutKey string
	lastGetKey string
}

func (s *spyStorage) PutObject(_ context.Context, key, _ string, _ io.Reader, _ int64) error {
	s.lastPutKey = key
	return nil
}

func (s *spyStorage) GetObject(_ context.Context, key string) (domain.ObjectStream, error) {
	s.lastGetKey = key
	return domain.ObjectStream{Body: io.NopCloser(strings.NewReader("ok")), ContentType: "application/pdf", ContentLength: 2}, nil
}

func TestHybridStorageRouting(t *testing.T) {
	localSpy := &spyStorage{}
	r2Spy := &spyStorage{}

	client, err := NewClient(localSpy, r2Spy)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Keuangan & SPJ -> WAJIB ke localfs
	if err := client.PutObject(context.Background(), "finance/2027/01/receipt.pdf", "application/pdf", strings.NewReader("x"), 1); err != nil {
		t.Fatalf("put finance failed: %v", err)
	}
	if localSpy.lastPutKey != "finance/2027/01/receipt.pdf" || r2Spy.lastPutKey != "" {
		t.Fatalf("dokumen keuangan harus masuk ke localfs saja, got local=%q r2=%q", localSpy.lastPutKey, r2Spy.lastPutKey)
	}

	if _, err := client.GetObject(context.Background(), "spj/2027/01/nota.jpg"); err != nil {
		t.Fatalf("get spj failed: %v", err)
	}
	if localSpy.lastGetKey != "spj/2027/01/nota.jpg" || r2Spy.lastGetKey != "" {
		t.Fatalf("dokumen spj harus dibaca dari localfs saja, got local=%q r2=%q", localSpy.lastGetKey, r2Spy.lastGetKey)
	}

	// Non-keuangan -> WAJIB ke R2
	if err := client.PutObject(context.Background(), "private/2027/01/rapor.pdf", "application/pdf", strings.NewReader("y"), 1); err != nil {
		t.Fatalf("put non-finance failed: %v", err)
	}
	if r2Spy.lastPutKey != "private/2027/01/rapor.pdf" {
		t.Fatalf("dokumen non-keuangan harus masuk ke R2, got r2=%q", r2Spy.lastPutKey)
	}

	if _, err := client.GetObject(context.Background(), "rapor/siswa-1/2026-1.pdf"); err != nil {
		t.Fatalf("get non-finance failed: %v", err)
	}
	if r2Spy.lastGetKey != "rapor/siswa-1/2026-1.pdf" {
		t.Fatalf("dokumen non-keuangan harus dibaca dari R2, got r2=%q", r2Spy.lastGetKey)
	}

	// Fail closed if local is nil
	if _, err := NewClient(nil, r2Spy); err == nil {
		t.Fatal("expected error when local storage is nil")
	}
}
