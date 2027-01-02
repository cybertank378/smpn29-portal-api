package localfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

const (
	defaultDirPerm  = 0o750
	defaultFilePerm = 0o640
)

var ErrInvalidPath = errors.New("object key tidak valid atau mengandung path traversal")

// Client mengimplementasikan domain.ObjectStorage menggunakan sistem file lokal.
type Client struct {
	baseDir string
}

// NewClient membuat instance penyimpanan lokal dan memastikan baseDir tersedia.
func NewClient(baseDir string) (*Client, error) {
	trimmed := strings.TrimSpace(baseDir)
	if trimmed == "" {
		trimmed = "./storage/private"
	}
	absBase, err := filepath.Abs(trimmed)
	if err != nil {
		return nil, fmt.Errorf("gagal menentukan path absolut direktori penyimpanan lokal: %w", err)
	}
	if err := os.MkdirAll(absBase, defaultDirPerm); err != nil {
		return nil, fmt.Errorf("gagal membuat direktori penyimpanan lokal: %w", err)
	}
	return &Client{baseDir: absBase}, nil
}

// resolveSafePath membersihkan key dan menolak segala bentuk path traversal atau path absolut.
func (c *Client) resolveSafePath(key string) (string, error) {
	if c == nil || c.baseDir == "" {
		return "", errors.New("klien penyimpanan lokal belum diinisialisasi")
	}
	if strings.ContainsRune(key, '\x00') {
		return "", ErrInvalidPath
	}
	raw := strings.TrimSpace(key)
	if raw == "" {
		return "", ErrInvalidPath
	}
	// Normalisasi backslash Windows ke slash agar deteksi traversal konsisten lintas OS.
	normalized := strings.ReplaceAll(raw, `\`, "/")
	if strings.HasPrefix(normalized, "/") || filepath.IsAbs(raw) {
		return "", ErrInvalidPath
	}
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return "", ErrInvalidPath
		}
	}

	cleaned := filepath.Clean(filepath.FromSlash(normalized))
	if cleaned == "." || cleaned == ".." || filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return "", ErrInvalidPath
	}

	target := filepath.Join(c.baseDir, cleaned)
	rel, err := filepath.Rel(c.baseDir, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", ErrInvalidPath
	}
	return target, nil
}

// PutObject menyimpan objek ke disk lokal secara atomik (tulis file sementara lalu rename).
func (c *Client) PutObject(_ context.Context, key, _ string, body io.Reader, _ int64) error {
	target, err := c.resolveSafePath(key)
	if err != nil {
		return err
	}
	if body == nil {
		return errors.New("body objek tidak boleh nil")
	}

	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, defaultDirPerm); err != nil {
		return fmt.Errorf("gagal membuat subdirektori penyimpanan lokal: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("gagal membuat file sementara: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if _, err := io.Copy(tmp, body); err != nil {
		cleanup()
		return fmt.Errorf("gagal menulis isi objek ke file lokal: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("gagal sinkronisasi file lokal: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("gagal menutup file sementara: %w", err)
	}
	if err := os.Chmod(tmpName, defaultFilePerm); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("gagal mengatur permission file lokal: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("gagal memindahkan file sementara ke tujuan akhir: %w", err)
	}
	return nil
}

// GetObject membuka stream objek lokal beserta ContentType dan ContentLength.
func (c *Client) GetObject(_ context.Context, key string) (domain.ObjectStream, error) {
	target, err := c.resolveSafePath(key)
	if err != nil {
		return domain.ObjectStream{}, err
	}

	f, err := os.Open(target)
	if err != nil {
		return domain.ObjectStream{}, fmt.Errorf("gagal membuka objek lokal: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return domain.ObjectStream{}, fmt.Errorf("gagal membaca metadata file lokal: %w", err)
	}
	if info.IsDir() {
		_ = f.Close()
		return domain.ObjectStream{}, ErrInvalidPath
	}

	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(target)))
	if contentType == "" {
		buf := make([]byte, 512)
		n, readErr := f.Read(buf)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			_ = f.Close()
			return domain.ObjectStream{}, fmt.Errorf("gagal mendeteksi tipe konten objek lokal: %w", readErr)
		}
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
			_ = f.Close()
			return domain.ObjectStream{}, fmt.Errorf("gagal reset pointer file lokal: %w", seekErr)
		}
		if n > 0 {
			contentType = http.DetectContentType(buf[:n])
		} else {
			contentType = "application/octet-stream"
		}
	}

	return domain.ObjectStream{
		Body:          f,
		ContentType:   contentType,
		ContentLength: info.Size(),
	}, nil
}
