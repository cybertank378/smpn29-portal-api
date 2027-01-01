package gateway_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/gateway"
)

// TestGateway_Blackbox menguji kontrak publik HTTP API Gateway (blackbox)
// menggunakan pola AAA (Arrange, Act, Assert) untuk kasus positif dan negatif.
func TestGateway_Blackbox(t *testing.T) {
	silentLog := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("Positive_CORSPreflightAllowsOfficialOrigin", func(t *testing.T) {
		// Arrange
		app := gateway.NewApp(gateway.Config{}, silentLog)
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/public/home", nil)
		req.Header.Set("Origin", "https://www.smpn29jkt.sch.id")
		req.Header.Set("Access-Control-Request-Method", "GET")

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil {
			t.Fatalf("request gagal: %v", err)
		}
		if resp.Header.Get("Access-Control-Allow-Origin") != "https://www.smpn29jkt.sch.id" {
			t.Fatalf("origin CORS tidak sesuai: %q", resp.Header.Get("Access-Control-Allow-Origin"))
		}
		if resp.Header.Get("Access-Control-Allow-Credentials") != "true" {
			t.Fatalf("Access-Control-Allow-Credentials harus true")
		}
		if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("header keamanan X-Content-Type-Options: nosniff wajib ada, dapat %q", resp.Header.Get("X-Content-Type-Options"))
		}
	})

	t.Run("Negative_UpstreamDownReturns502StandardError", func(t *testing.T) {
		// Arrange
		app := gateway.NewApp(gateway.Config{
			OpsServiceURL: "http://127.0.0.1:1", // port tidak aktif
		}, silentLog)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/home", nil)

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil {
			t.Fatalf("request gagal: %v", err)
		}
		if resp.StatusCode != http.StatusBadGateway {
			t.Fatalf("diharapkan 502 Bad Gateway, dapat %d", resp.StatusCode)
		}
		var envelope struct {
			Success bool `json:"success"`
			Error   struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
			t.Fatalf("respons error bukan JSON valid: %v", err)
		}
		if envelope.Success || envelope.Error.Code != "UPSTREAM_UNAVAILABLE" {
			t.Fatalf("format error tidak sesuai: %+v", envelope)
		}
	})

	t.Run("Negative_HealthDegradedWhenDownstreamUnavailable", func(t *testing.T) {
		// Arrange
		healthySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer healthySrv.Close()

		app := gateway.NewApp(gateway.Config{
			AuthServiceURL:     healthySrv.URL,
			AcademicServiceURL: healthySrv.URL,
			OpsServiceURL:      healthySrv.URL,
			WorkerServiceURL:   "http://127.0.0.1:1", // worker down
		}, silentLog)

		// Act
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/health", nil))

		// Assert
		if err != nil {
			t.Fatalf("request gagal: %v", err)
		}
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("diharapkan 503 saat salah satu downstream down, dapat %d", resp.StatusCode)
		}
		body, _ := io.ReadAll(resp.Body)
		if !strings.Contains(string(body), "degraded") {
			t.Fatalf("body seharusnya mengandung status degraded, dapat %s", string(body))
		}
	})

	t.Run("Negative_FeedbackRateLimitReturns429", func(t *testing.T) {
		// Arrange
		okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
		}))
		defer okSrv.Close()

		app := gateway.NewApp(gateway.Config{OpsServiceURL: okSrv.URL}, silentLog)

		// Act: 5 kali sukses, ke-6 harus ditolak rate limit
		var lastStatus int
		for range 6 {
			resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/v1/public/feedback", strings.NewReader(`{}`)))
			if err != nil {
				t.Fatalf("request gagal: %v", err)
			}
			lastStatus = resp.StatusCode
		}

		// Assert
		if lastStatus != http.StatusTooManyRequests {
			t.Fatalf("permintaan ke-6 seharusnya 429 Too Many Requests, dapat %d", lastStatus)
		}
	})
}
