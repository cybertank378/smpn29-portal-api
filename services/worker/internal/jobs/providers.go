package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/domain"
)

const defaultProviderTimeout = 10 * time.Second

// ProviderConfig menyimpan konfigurasi endpoint & kredensial provider eksternal untuk worker-service.
type ProviderConfig struct {
	NotifyWebhookURL  string
	NotifyAPIKey      string
	MoodleAPIURL      string
	MoodleAPIToken    string
	R2Endpoint        string
	R2AccessKeyID     string
	R2SecretAccessKey string
	R2Bucket          string
	R2Region          string
	HTTPClient        *http.Client
	PGPool            *pgxpool.Pool
}

// Providers mengimplementasikan handler konkret untuk NOTIFY_BROADCAST, SYNC_MOODLE_COHORT,
// dan GENERATE_RAPOR_PDF agar siap terhubung ke vendor via environment variable.
type Providers struct {
	cfg        ProviderConfig
	httpClient *http.Client
	s3Client   *s3.Client
	pgPool     *pgxpool.Pool
	log        *slog.Logger
}

// NewProviders membangun instance Providers. Jika kredensial R2 belum lengkap, s3Client tetap nil.
func NewProviders(cfg ProviderConfig, log *slog.Logger) *Providers {
	if log == nil {
		log = slog.Default()
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultProviderTimeout}
	}

	var r2Client *s3.Client
	if cfg.R2Endpoint != "" && cfg.R2AccessKeyID != "" && cfg.R2SecretAccessKey != "" && cfg.R2Bucket != "" {
		region := cfg.R2Region
		if region == "" {
			region = "auto"
		}
		awsCfg := aws.Config{
			Region:      region,
			Credentials: credentials.NewStaticCredentialsProvider(cfg.R2AccessKeyID, cfg.R2SecretAccessKey, ""),
		}
		r2Client = s3.NewFromConfig(awsCfg, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(cfg.R2Endpoint)
			o.UsePathStyle = true
		})
	}

	return &Providers{
		cfg:        cfg,
		httpClient: client,
		s3Client:   r2Client,
		pgPool:     cfg.PGPool,
		log:        log,
	}
}

// insertInAppNotifications menyisipkan notifikasi in-app secara batch idempoten untuk penerima userIds.
func (p *Providers) insertInAppNotifications(ctx context.Context, job domain.AsyncJob) error {
	if p.pgPool == nil {
		return nil
	}
	userIDs := stringSliceField(job.Payload, "userIds")
	if len(userIDs) == 0 {
		userIDs = stringSliceField(job.Payload, "parentUserIds")
	}
	if len(userIDs) == 0 {
		return nil
	}
	title := stringField(job.Payload, "title")
	if title == "" {
		title = "Pemberitahuan Sekolah"
	}
	body := stringField(job.Payload, "message")
	category := strings.ToUpper(stringField(job.Payload, "category"))
	switch category {
	case "ATTENDANCE", "LEAVE", "GRADE", "ANNOUNCEMENT", "SYSTEM":
	default:
		category = "SYSTEM"
	}
	entityType := stringField(job.Payload, "entityType")
	entityID := stringField(job.Payload, "entityId")

	qCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	batch := &pgx.Batch{}
	for _, uid := range userIDs {
		batch.Queue(`
			INSERT INTO notifications (user_id, title, body, category, entity_type, entity_id)
			VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''))
			ON CONFLICT DO NOTHING
		`, uid, title, body, category, entityType, entityID)
	}
	res := p.pgPool.SendBatch(qCtx, batch)
	defer func() { _ = res.Close() }()
	for range userIDs {
		if _, err := res.Exec(); err != nil {
			return fmt.Errorf("gagal menyisipkan notifikasi in-app: %w", err)
		}
	}
	p.log.Info("notifikasi in-app tersimpan", slog.String("job_id", job.ID), slog.Int("count", len(userIDs)))
	return nil
}

// HandleNotifyBroadcast mengirim notifikasi in-app (PostgreSQL) dan/atau webhook HTTP eksternal.
func (p *Providers) HandleNotifyBroadcast(ctx context.Context, job domain.AsyncJob) error {
	if err := p.insertInAppNotifications(ctx, job); err != nil {
		return err
	}
	if p.cfg.NotifyWebhookURL == "" {
		p.log.Warn("NOTIFY_WEBHOOK_URL belum dikonfigurasi, webhook NOTIFY_BROADCAST dilewati",
			slog.String("job_id", job.ID))
		return nil
	}

	message := stringField(job.Payload, "message")
	if message == "" {
		return fmt.Errorf("payload NOTIFY_BROADCAST wajib memiliki field message")
	}

	body, err := json.Marshal(job.Payload)
	if err != nil {
		return fmt.Errorf("gagal serialisasi payload NOTIFY_BROADCAST: %w", err)
	}

	reqCtx, cancel := context.WithTimeout(ctx, defaultProviderTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, p.cfg.NotifyWebhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("gagal membuat request webhook notifikasi: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if p.cfg.NotifyAPIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.cfg.NotifyAPIKey)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("gagal memanggil webhook notifikasi: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("webhook notifikasi mengembalikan HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	p.log.Info("NOTIFY_BROADCAST terkirim", slog.String("job_id", job.ID), slog.Int("status", resp.StatusCode))
	return nil
}

// HandleSyncMoodleCohort menambahkan anggota ke cohort Moodle 5.3 melalui REST Web Service bawaan.
func (p *Providers) HandleSyncMoodleCohort(ctx context.Context, job domain.AsyncJob) error {
	if p.cfg.MoodleAPIURL == "" || p.cfg.MoodleAPIToken == "" {
		p.log.Warn("MOODLE_API_URL/MOODLE_API_TOKEN belum dikonfigurasi, job SYNC_MOODLE_COHORT dilewati",
			slog.String("job_id", job.ID))
		return nil
	}

	cohortID := stringField(job.Payload, "cohortId")
	userID := stringField(job.Payload, "userId")
	if cohortID == "" || userID == "" {
		return fmt.Errorf("payload SYNC_MOODLE_COHORT wajib memiliki cohortId dan userId")
	}

	form := url.Values{}
	form.Set("wstoken", p.cfg.MoodleAPIToken)
	form.Set("wsfunction", "core_cohort_add_cohort_members")
	form.Set("moodlewsrestformat", "json")
	form.Set("members[0][cohorttype][type]", "idnumber")
	form.Set("members[0][cohorttype][value]", cohortID)
	form.Set("members[0][usertype][type]", "username")
	form.Set("members[0][usertype][value]", userID)

	reqCtx, cancel := context.WithTimeout(ctx, defaultProviderTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, p.cfg.MoodleAPIURL, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("gagal membuat request Moodle cohort sync: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("gagal memanggil Moodle cohort sync: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if readErr != nil {
		return fmt.Errorf("gagal membaca respons Moodle cohort sync: %w", readErr)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("Moodle cohort sync mengembalikan HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var moodleErr struct {
		Exception string `json:"exception"`
		Message   string `json:"message"`
	}
	if json.Unmarshal(raw, &moodleErr) == nil && moodleErr.Exception != "" {
		return fmt.Errorf("Moodle cohort sync error (%s): %s", moodleErr.Exception, moodleErr.Message)
	}

	p.log.Info("SYNC_MOODLE_COHORT berhasil",
		slog.String("job_id", job.ID),
		slog.String("cohort_id", cohortID),
		slog.String("user_id", userID),
	)
	return nil
}

// HandleGenerateRaporPDF membuat file PDF ringkas e-Rapor dan mengunggahnya ke Cloudflare R2.
func (p *Providers) HandleGenerateRaporPDF(ctx context.Context, job domain.AsyncJob) error {
	studentID := stringField(job.Payload, "studentId")
	semester := stringField(job.Payload, "semester")
	if studentID == "" || semester == "" {
		return fmt.Errorf("payload GENERATE_RAPOR_PDF wajib memiliki studentId dan semester")
	}

	studentName := stringField(job.Payload, "studentName")
	if studentName == "" {
		studentName = studentID
	}
	className := stringField(job.Payload, "className")

	pdfBytes := BuildMinimalRaporPDF(studentName, className, semester)
	objectKey := fmt.Sprintf("rapor/%s/%s.pdf", sanitizeKeyPart(studentID), sanitizeKeyPart(semester))

	if p.s3Client == nil {
		p.log.Warn("Cloudflare R2 belum dikonfigurasi, PDF e-Rapor dibuat tetapi belum diunggah",
			slog.String("job_id", job.ID),
			slog.String("object_key", objectKey),
			slog.Int("size_bytes", len(pdfBytes)),
		)
		return nil
	}

	putCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	_, err := p.s3Client.PutObject(putCtx, &s3.PutObjectInput{
		Bucket:        aws.String(p.cfg.R2Bucket),
		Key:           aws.String(objectKey),
		Body:          bytes.NewReader(pdfBytes),
		ContentType:   aws.String("application/pdf"),
		ContentLength: aws.Int64(int64(len(pdfBytes))),
	})
	if err != nil {
		return fmt.Errorf("gagal mengunggah PDF e-Rapor ke R2 key=%s: %w", objectKey, err)
	}

	p.log.Info("GENERATE_RAPOR_PDF berhasil diunggah ke R2",
		slog.String("job_id", job.ID),
		slog.String("object_key", objectKey),
		slog.Int("size_bytes", len(pdfBytes)),
	)
	return nil
}

// BuildMinimalRaporPDF menghasilkan dokumen PDF 1.4 valid ringkas tanpa dependensi eksternal.
func BuildMinimalRaporPDF(studentName, className, semester string) []byte {
	lines := []string{
		"SMP NEGERI 29 JAKARTA - RINGKASAN E-RAPOR",
		"Nama Siswa : " + escapePDFText(studentName),
		"Kelas      : " + escapePDFText(className),
		"Semester   : " + escapePDFText(semester),
		"Dibuat     : " + time.Now().UTC().Format("2006-01-02 15:04 UTC"),
	}

	var stream bytes.Buffer
	stream.WriteString("BT\n/F1 12 Tf\n50 760 Td\n18 TL\n")
	for i, line := range lines {
		if i > 0 {
			stream.WriteString("T*\n")
		}
		stream.WriteString("(")
		stream.WriteString(line)
		stream.WriteString(") Tj\n")
	}
	stream.WriteString("ET\n")
	streamData := stream.String()

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")

	offsets := make([]int, 0, 6)
	writeObj := func(id int, content string) {
		offsets = append(offsets, buf.Len())
		buf.WriteString(strconv.Itoa(id))
		buf.WriteString(" 0 obj\n")
		buf.WriteString(content)
		buf.WriteString("\nendobj\n")
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>")
	writeObj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	writeObj(5, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(streamData), streamData))

	xrefOffset := buf.Len()
	buf.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1))
	for _, off := range offsets {
		buf.WriteString(fmt.Sprintf("%010d 00000 n \n", off))
	}
	buf.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xrefOffset))
	return buf.Bytes()
}

func stringSliceField(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	raw, ok := m[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	default:
		return nil
	}
}

func stringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	raw, ok := m[key]
	if !ok || raw == nil {
		return ""
	}
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatInt(int64(v), 10)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func escapePDFText(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`, "\r", " ", "\n", " ")
	return r.Replace(s)
}

func sanitizeKeyPart(s string) string {
	var out strings.Builder
	for _, ch := range strings.TrimSpace(s) {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			out.WriteRune(ch)
		}
	}
	if out.Len() == 0 {
		return "unknown"
	}
	return out.String()
}
