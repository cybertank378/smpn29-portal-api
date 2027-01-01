package r2

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/smpn29jkt/smpn29-portal-api/services/ops/internal/domain"
)

// Config menyimpan konfigurasi koneksi Cloudflare R2.
type Config struct {
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	Region          string
}

// Client mengimplementasikan domain.ObjectStorage untuk upload & streaming privat Cloudflare R2.
type Client struct {
	s3Client *s3.Client
	bucket   string
}

// New membuat instance klien Cloudflare R2.
func New(cfg Config) (*Client, error) {
	if cfg.Endpoint == "" || cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" || cfg.Bucket == "" {
		return nil, errors.New("konfigurasi Cloudflare R2 belum lengkap")
	}
	region := cfg.Region
	if region == "" {
		region = "auto"
	}

	awsCfg := aws.Config{
		Region: region,
		Credentials: credentials.NewStaticCredentialsProvider(
			cfg.AccessKeyID,
			cfg.SecretAccessKey,
			"",
		),
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.Endpoint)
		o.UsePathStyle = true
	})

	return &Client{
		s3Client: client,
		bucket:   cfg.Bucket,
	}, nil
}

// PutObject mengunggah objek privat ke bucket Cloudflare R2.
func (c *Client) PutObject(ctx context.Context, key, contentType string, body io.Reader, size int64) error {
	if c == nil || c.s3Client == nil {
		return errors.New("klien Cloudflare R2 belum diinisialisasi")
	}
	if key == "" {
		return errors.New("object key R2 tidak boleh kosong")
	}
	input := &s3.PutObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
		Body:   body,
	}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}
	if size >= 0 {
		input.ContentLength = aws.Int64(size)
	}
	if _, err := c.s3Client.PutObject(ctx, input); err != nil {
		return fmt.Errorf("gagal mengunggah objek ke R2: %w", err)
	}
	return nil
}

// GetObject membuka stream objek privat dari Cloudflare R2.
func (c *Client) GetObject(ctx context.Context, key string) (domain.ObjectStream, error) {
	if c == nil || c.s3Client == nil {
		return domain.ObjectStream{}, errors.New("klien Cloudflare R2 belum diinisialisasi")
	}
	if key == "" {
		return domain.ObjectStream{}, errors.New("object key R2 tidak boleh kosong")
	}

	out, err := c.s3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return domain.ObjectStream{}, fmt.Errorf("gagal mengambil objek dari R2: %w", err)
	}

	contentType := "application/octet-stream"
	if out.ContentType != nil && *out.ContentType != "" {
		contentType = *out.ContentType
	}
	var length int64
	if out.ContentLength != nil {
		length = *out.ContentLength
	}
	return domain.ObjectStream{
		Body:          out.Body,
		ContentType:   contentType,
		ContentLength: length,
	}, nil
}

// Delete menghapus objek privat dari bucket Cloudflare R2.
func (c *Client) Delete(ctx context.Context, key string) error {
	if c == nil || c.s3Client == nil {
		return errors.New("klien Cloudflare R2 belum diinisialisasi")
	}
	if key == "" {
		return errors.New("object key R2 tidak boleh kosong")
	}
	if _, err := c.s3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}); err != nil {
		return fmt.Errorf("gagal menghapus objek dari R2: %w", err)
	}
	return nil
}
