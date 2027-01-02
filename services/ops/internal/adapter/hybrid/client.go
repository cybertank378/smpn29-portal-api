package hybrid

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

// Client merutekan dokumen keuangan (prefix "finance/" atau "spj/") secara ketat
// ke penyimpanan lokal privat (localfs), sedangkan seluruh dokumen lainnya ke Cloudflare R2.
type Client struct {
	local domain.ObjectStorage
	r2    domain.ObjectStorage
}

// NewClient membuat adapter penyimpanan hybrid.
// local wajib non-nil agar dokumen keuangan tidak pernah bocor/dialihkan ke cloud R2.
func NewClient(local, r2 domain.ObjectStorage) (*Client, error) {
	if local == nil {
		return nil, errors.New("storage lokal wajib diinisialisasi untuk dokumen keuangan")
	}
	return &Client{local: local, r2: r2}, nil
}

// IsFinanceKey memeriksa apakah object key termasuk dokumen keuangan yang wajib lokal.
func IsFinanceKey(key string) bool {
	cleaned := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(key)), "/")
	return strings.HasPrefix(cleaned, "finance/") || strings.HasPrefix(cleaned, "spj/")
}

func (c *Client) selectBackend(key string) (domain.ObjectStorage, error) {
	if IsFinanceKey(key) {
		return c.local, nil
	}
	if c.r2 != nil {
		return c.r2, nil
	}
	return c.local, nil
}

// PutObject menyimpan dokumen ke localfs (keuangan) atau Cloudflare R2 (non-keuangan).
func (c *Client) PutObject(ctx context.Context, key, contentType string, body io.Reader, size int64) error {
	backend, err := c.selectBackend(key)
	if err != nil {
		return err
	}
	return backend.PutObject(ctx, key, contentType, body, size)
}

// GetObject mengambil stream dokumen dari backend yang sesuai berdasarkan prefix key.
func (c *Client) GetObject(ctx context.Context, key string) (domain.ObjectStream, error) {
	backend, err := c.selectBackend(key)
	if err != nil {
		return domain.ObjectStream{}, err
	}
	return backend.GetObject(ctx, key)
}
