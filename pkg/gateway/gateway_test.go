package gateway

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newMockUpstream(body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"success":true,"data":{"status":"ok"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "smpn29_session=abc; Domain=.smpn29jkt.sch.id; HttpOnly")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
}

func TestGatewayRoutingHealthOpenAPIAndMetrics(t *testing.T) {
	authSrv := newMockUpstream(`{"upstream":"auth"}`)
	defer authSrv.Close()
	acadSrv := newMockUpstream(`{"upstream":"academic"}`)
	defer acadSrv.Close()
	opsSrv := newMockUpstream(`{"upstream":"ops"}`)
	defer opsSrv.Close()
	workerSrv := newMockUpstream(`{"upstream":"worker"}`)
	defer workerSrv.Close()

	silentLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	app := NewApp(Config{
		AuthServiceURL:     authSrv.URL,
		AcademicServiceURL: acadSrv.URL,
		OpsServiceURL:      opsSrv.URL,
		WorkerServiceURL:   workerSrv.URL,
	}, silentLog)

	// 1. Parallel /health -> 200
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/health", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("health seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}

	// 2. /openapi.json valid & memiliki skema wajib
	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("openapi seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	var spec map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&spec); err != nil {
		t.Fatalf("openapi bukan JSON valid: %v", err)
	}
	schemas := spec["components"].(map[string]any)["schemas"].(map[string]any)
	for _, required := range []string{"AuthUser", "TrafficMonitor", "PublicHome", "PaginationMeta", "ApiError"} {
		if _, ok := schemas[required]; !ok {
			t.Fatalf("skema OpenAPI %s tidak ditemukan", required)
		}
	}

	// 3. Reverse proxy routing & penerusan Set-Cookie
	routes := map[string]string{
		"/api/v1/auth/me":          "auth",
		"/api/v1/admin/users":      "auth",
		"/api/v1/teacher/journals": "academic",
		"/api/v1/parent/children":  "academic",
		"/api/v1/public/home":      "ops",
		"/api/v1/files/doc-1":      "ops",
		"/api/v1/monitor":          "worker",
		"/api/v1/attendance/scan":  "worker",
	}
	for path, want := range routes {
		method := http.MethodGet
		if path == "/api/v1/attendance/scan" {
			method = http.MethodPost
		}
		resp, err := app.Test(httptest.NewRequest(method, path, nil))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("route %s gagal: err=%v status=%d", path, err, resp.StatusCode)
		}
		body, _ := io.ReadAll(resp.Body)
		if !strings.Contains(string(body), want) {
			t.Fatalf("route %s seharusnya menuju %s, dapat %s", path, want, string(body))
		}
		if path == "/api/v1/auth/me" && !strings.Contains(resp.Header.Get("Set-Cookie"), "smpn29_session=abc") {
			t.Fatalf("header Set-Cookie tidak diteruskan pada %s", path)
		}
	}

	// 4. /metrics Prometheus format
	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("metrics seharusnya 200, dapat err=%v status=%d", err, resp.StatusCode)
	}
	metricsBody, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(metricsBody), "http_requests_total") {
		t.Fatalf("output /metrics tidak mengandung http_requests_total")
	}
}
