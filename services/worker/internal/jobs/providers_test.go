package jobs

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/smpn29jkt/smpn29-portal-api/services/worker/internal/domain"
)

func TestProviders_HandleNotifyBroadcast(t *testing.T) {
	t.Run("Positive_SendsWebhookWithBearerKey", func(t *testing.T) {
		// Arrange
		var gotAuth string
		var gotMethod string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			gotMethod = r.Method
			w.WriteHeader(http.StatusAccepted)
		}))
		defer srv.Close()

		p := NewProviders(ProviderConfig{
			NotifyWebhookURL: srv.URL,
			NotifyAPIKey:     "secret-key",
			HTTPClient:       srv.Client(),
		}, nil)

		// Act
		err := p.HandleNotifyBroadcast(context.Background(), domain.AsyncJob{
			ID:      "job-1",
			Type:    domain.JobNotifyBroadcast,
			Payload: map[string]any{"message": "Pengumuman libur sekolah"},
		})

		// Assert
		if err != nil {
			t.Fatalf("diharapkan sukses, dapat error: %v", err)
		}
		if gotMethod != http.MethodPost || gotAuth != "Bearer secret-key" {
			t.Fatalf("request tidak sesuai: method=%s auth=%s", gotMethod, gotAuth)
		}
	})

	t.Run("Negative_ReturnsErrorOnWebhookFailure", func(t *testing.T) {
		// Arrange
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "upstream down", http.StatusBadGateway)
		}))
		defer srv.Close()

		p := NewProviders(ProviderConfig{
			NotifyWebhookURL: srv.URL,
			HTTPClient:       srv.Client(),
		}, nil)

		// Act
		err := p.HandleNotifyBroadcast(context.Background(), domain.AsyncJob{
			ID:      "job-2",
			Type:    domain.JobNotifyBroadcast,
			Payload: map[string]any{"message": "Tes gagal"},
		})

		// Assert
		if err == nil {
			t.Fatal("diharapkan error saat webhook mengembalikan HTTP 502")
		}
	})
}

func TestProviders_HandleSyncMoodleCohort(t *testing.T) {
	t.Run("Positive_CallsCoreCohortAddMembers", func(t *testing.T) {
		// Arrange
		var gotFn string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := r.ParseForm(); err == nil {
				gotFn = r.FormValue("wsfunction")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"warnings":[]}`))
		}))
		defer srv.Close()

		p := NewProviders(ProviderConfig{
			MoodleAPIURL:   srv.URL,
			MoodleAPIToken: "tok-123",
			HTTPClient:     srv.Client(),
		}, nil)

		// Act
		err := p.HandleSyncMoodleCohort(context.Background(), domain.AsyncJob{
			ID:      "job-3",
			Type:    domain.JobSyncMoodleCohort,
			Payload: map[string]any{"cohortId": "KELAS-9A", "userId": "siswa01"},
		})

		// Assert
		if err != nil {
			t.Fatalf("diharapkan sukses, dapat error: %v", err)
		}
		if gotFn != "core_cohort_add_cohort_members" {
			t.Fatalf("wsfunction tidak sesuai: %s", gotFn)
		}
	})

	t.Run("Negative_ReturnsErrorOnMoodleException", func(t *testing.T) {
		// Arrange
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"exception":"invalid_parameter_exception","message":"Invalid cohort"}`))
		}))
		defer srv.Close()

		p := NewProviders(ProviderConfig{
			MoodleAPIURL:   srv.URL,
			MoodleAPIToken: "tok-123",
			HTTPClient:     srv.Client(),
		}, nil)

		// Act
		err := p.HandleSyncMoodleCohort(context.Background(), domain.AsyncJob{
			ID:      "job-4",
			Type:    domain.JobSyncMoodleCohort,
			Payload: map[string]any{"cohortId": "BAD", "userId": "siswa01"},
		})

		// Assert
		if err == nil || !strings.Contains(err.Error(), "invalid_parameter_exception") {
			t.Fatalf("diharapkan error Moodle exception, dapat: %v", err)
		}
	})
}

func TestBuildMinimalRaporPDF(t *testing.T) {
	// Arrange & Act
	pdf := BuildMinimalRaporPDF("Budi (IX-A)", "9A", "2026-Ganjil")

	// Assert
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) {
		t.Fatal("header PDF tidak valid")
	}
	if !bytes.Contains(pdf, []byte("%%EOF")) {
		t.Fatal("trailer EOF PDF tidak ditemukan")
	}
}
