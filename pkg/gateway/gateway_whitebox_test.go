package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type stubRateLimiter struct {
	allow bool
	err   error
	calls int
}

func (s *stubRateLimiter) AllowRateLimit(_ context.Context, _ string, _ int64, _ time.Duration) (bool, error) {
	s.calls++
	return s.allow, s.err
}

func TestGateway_DistributedRateLimiter_Whitebox(t *testing.T) {
	t.Run("Negative_RejectsWhenDistributedLimiterDenies", func(t *testing.T) {
		// Arrange
		stub := &stubRateLimiter{allow: false}
		app := NewApp(Config{RateLimiter: stub}, nil)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/public/feedback", nil)

		// Act
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test gagal: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()

		// Assert
		if stub.calls != 1 {
			t.Fatalf("diharapkan distributed limiter dipanggil 1 kali, dapat %d", stub.calls)
		}
		if resp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("diharapkan HTTP 429, dapat %d", resp.StatusCode)
		}
	})

	t.Run("Positive_FallsBackToMemoryWhenRedisErrors", func(t *testing.T) {
		// Arrange
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
		}))
		defer upstream.Close()

		stub := &stubRateLimiter{allow: false, err: errors.New("redis unreachable")}
		app := NewApp(Config{
			OpsServiceURL: upstream.URL,
			RateLimiter:   stub,
		}, nil)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/public/feedback", nil)

		// Act
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test gagal: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()

		// Assert
		if stub.calls != 1 {
			t.Fatalf("diharapkan distributed limiter dipanggil 1 kali, dapat %d", stub.calls)
		}
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("diharapkan fallback in-memory meneruskan request ke upstream (HTTP 201), dapat %d", resp.StatusCode)
		}
	})
}

// TestMemoryLimiter_Allow_Whitebox menguji logika internal memoryLimiter (whitebox)
// dengan pola AAA (Arrange, Act, Assert) untuk kasus positif dan negatif.
func TestMemoryLimiter_Allow_Whitebox(t *testing.T) {
	t.Run("Positive_AllowsRequestsWithinLimit", func(t *testing.T) {
		// Arrange
		limiter := newMemoryLimiter()
		key := "auth:127.0.0.1"

		// Act
		first := limiter.allow(key, 2, time.Minute)
		second := limiter.allow(key, 2, time.Minute)

		// Assert
		if !first || !second {
			t.Fatalf("diharapkan kedua permintaan diizinkan, dapat first=%v second=%v", first, second)
		}
	})

	t.Run("Negative_BlocksRequestExceedingLimit", func(t *testing.T) {
		// Arrange
		limiter := newMemoryLimiter()
		key := "feedback:127.0.0.2"
		_ = limiter.allow(key, 1, time.Minute)

		// Act
		second := limiter.allow(key, 1, time.Minute)

		// Assert
		if second {
			t.Fatal("diharapkan permintaan kedua ditolak karena melebihi batas limit=1")
		}
	})

	t.Run("Positive_ResetsWindowAfterExpiry", func(t *testing.T) {
		// Arrange
		limiter := newMemoryLimiter()
		key := "mut:127.0.0.3"
		limiter.entries[key] = rateEntry{
			count:   100,
			resetAt: time.Now().Add(-1 * time.Second),
		}

		// Act
		allowed := limiter.allow(key, 1, time.Minute)

		// Assert
		if !allowed {
			t.Fatal("diharapkan counter di-reset setelah window kedaluwarsa")
		}
	})
}

func TestGateway_SwaggerUIAndRootRedirect(t *testing.T) {
	// Arrange
	app := NewApp(Config{}, nil)

	// Act: root redirects to /swagger
	rootResp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatalf("GET / gagal: %v", err)
	}
	defer func() { _ = rootResp.Body.Close() }()

	// Assert
	if rootResp.StatusCode != http.StatusFound || rootResp.Header.Get("Location") != "/swagger" {
		t.Fatalf("diharapkan redirect 302 ke /swagger, dapat status=%d location=%q", rootResp.StatusCode, rootResp.Header.Get("Location"))
	}

	// Act: /swagger renders Swagger UI HTML
	swagResp, err := app.Test(httptest.NewRequest(http.MethodGet, "/swagger", nil))
	if err != nil {
		t.Fatalf("GET /swagger gagal: %v", err)
	}
	defer func() { _ = swagResp.Body.Close() }()

	// Assert
	if swagResp.StatusCode != http.StatusOK {
		t.Fatalf("diharapkan HTTP 200 untuk /swagger, dapat %d", swagResp.StatusCode)
	}
	if ct := swagResp.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type tidak sesuai: %s", ct)
	}
}
