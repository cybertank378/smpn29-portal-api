package localfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestLocalFS_PutGetAndPathTraversal(t *testing.T) {
	dir := t.TempDir()
	client, err := NewClient(dir)
	if err != nil {
		t.Fatalf("gagal membuat client localfs: %v", err)
	}

	// 1. Put & Get file PDF dalam subdirektori bersarang
	pdfContent := []byte("%PDF-1.4\n%test dokumen smpn29\n")
	key := "rapor/2027/siswa-1.pdf"
	if err := client.PutObject(context.Background(), key, "application/pdf", bytes.NewReader(pdfContent), int64(len(pdfContent))); err != nil {
		t.Fatalf("PutObject gagal: %v", err)
	}

	stream, err := client.GetObject(context.Background(), key)
	if err != nil {
		t.Fatalf("GetObject gagal: %v", err)
	}
	defer func() { _ = stream.Body.Close() }()

	if stream.ContentLength != int64(len(pdfContent)) {
		t.Fatalf("ContentLength tidak sesuai: dapat %d, diharapkan %d", stream.ContentLength, len(pdfContent))
	}
	if !strings.Contains(stream.ContentType, "pdf") {
		t.Fatalf("ContentType diharapkan PDF, dapat %q", stream.ContentType)
	}
	got, err := io.ReadAll(stream.Body)
	if err != nil || !bytes.Equal(got, pdfContent) {
		t.Fatalf("isi file tidak sesuai: err=%v got=%q", err, got)
	}

	// 2. Put & Get file tanpa ekstensi -> fallback http.DetectContentType
	txtContent := []byte("Halo dunia SMPN 29 Jakarta")
	if err := client.PutObject(context.Background(), "notes/plain", "", bytes.NewReader(txtContent), int64(len(txtContent))); err != nil {
		t.Fatalf("PutObject tanpa ekstensi gagal: %v", err)
	}
	txtStream, err := client.GetObject(context.Background(), "notes/plain")
	if err != nil {
		t.Fatalf("GetObject tanpa ekstensi gagal: %v", err)
	}
	_ = txtStream.Body.Close()
	if !strings.HasPrefix(txtStream.ContentType, "text/plain") {
		t.Fatalf("diharapkan deteksi text/plain, dapat %q", txtStream.ContentType)
	}

	// 3. Penolakan serangan path traversal
	badKeys := []string{
		"",
		"../../etc/passwd",
		`..\..\windows\win.ini`,
		"/etc/passwd",
		"sub/../../escape.txt",
		"../secret.pdf",
		"..",
		"bad\x00key.pdf",
	}
	for _, bad := range badKeys {
		if err := client.PutObject(context.Background(), bad, "application/pdf", bytes.NewReader(pdfContent), int64(len(pdfContent))); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("PutObject(%q) seharusnya ditolak ErrInvalidPath, dapat %v", bad, err)
		}
		if _, err := client.GetObject(context.Background(), bad); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("GetObject(%q) seharusnya ditolak ErrInvalidPath, dapat %v", bad, err)
		}
	}
}
