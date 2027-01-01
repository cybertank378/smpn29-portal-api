package logreader

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

const (
	chunkSize       = 64 * 1024 // 64 KiB agar RAM tetap hemat meski file > 500 MB
	defaultMaxBytes = 2 << 20   // 2 MiB batas pembacaan mundur
	defaultMaxLines = 500
	recentLimit     = 50
)

var defaultWorkers = []string{"smpn29-lms1", "smpn29-lms2", "smpn29-lms3"}

// LogEntry merepresentasikan satu baris log upstream Moodle.
type LogEntry struct {
	Timestamp string  `json:"timestamp"`
	Worker    string  `json:"worker"`
	Status    int     `json:"status"`
	LatencyMs float64 `json:"latencyMs"`
	Method    string  `json:"method,omitempty"`
	Path      string  `json:"path,omitempty"`
	Raw       string  `json:"raw,omitempty"`
}

// MonitorSnapshot adalah respons JSON untuk /dashboard/admin/monitor di smpn29-portal-web.
type MonitorSnapshot struct {
	TotalRequests      int            `json:"totalRequests"`
	ActiveWorkers      []string       `json:"activeWorkers"`
	ActiveWorkerCount  int            `json:"activeWorkerCount"`
	AvgLatencyMs       float64        `json:"avgLatencyMs"`
	Error5xxPercent    float64        `json:"error5xxPercent"`
	WorkerDistribution map[string]int `json:"workerDistribution"`
	RecentLogs         []LogEntry     `json:"recentLogs"`
}

// ParseWorkerMap mengurai string ENV seperti "172.22.0.10=smpn29-lms1,172.22.0.11:smpn29-lms2".
func ParseWorkerMap(raw string) map[string]string {
	m := make(map[string]string)
	for _, pair := range strings.Split(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		var k, v string
		var ok bool
		if strings.Contains(pair, "=") {
			k, v, ok = strings.Cut(pair, "=")
		} else {
			k, v, ok = strings.Cut(pair, ":")
		}
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			m[k] = v
		}
	}
	return m
}

// ReadTailMetrics membaca file log dari akhir file (reverse stream) dan menghitung metrik.
// Jika file belum ada atau kosong, mengembalikan snapshot kosong secara graceful.
func ReadTailMetrics(filePath string, workerMap map[string]string, maxLines int) (MonitorSnapshot, error) {
	if filePath == "" {
		return MonitorSnapshot{
			ActiveWorkers:      []string{},
			WorkerDistribution: map[string]int{},
			RecentLogs:         []LogEntry{},
		}, nil
	}
	if maxLines <= 0 {
		maxLines = defaultMaxLines
	}
	lines, err := readLastLines(filePath, maxLines, defaultMaxBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return MonitorSnapshot{
				ActiveWorkers:      []string{},
				WorkerDistribution: map[string]int{},
				RecentLogs:         []LogEntry{},
			}, nil
		}
		return MonitorSnapshot{}, err
	}
	return SummarizeLines(lines, workerMap), nil
}

// SummarizeLines mengurai daftar baris log dengan pemetaan IP worker dinamis.
func SummarizeLines(lines []string, workerMap map[string]string) MonitorSnapshot {
	dist := make(map[string]int)
	activeSet := make(map[string]struct{})
	var totalLatency float64
	var latencySamples int
	var error5xx int

	parsed := make([]LogEntry, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		entry := parseLine(trimmed, workerMap)
		parsed = append(parsed, entry)

		if entry.Worker != "" {
			dist[entry.Worker]++
			if slices.Contains(defaultWorkers, entry.Worker) || isMappedWorker(entry.Worker, workerMap) {
				activeSet[entry.Worker] = struct{}{}
			}
		}
		if entry.LatencyMs > 0 {
			totalLatency += entry.LatencyMs
			latencySamples++
		}
		if entry.Status >= 500 && entry.Status < 600 {
			error5xx++
		}
	}

	total := len(parsed)
	avgLatency := 0.0
	if latencySamples > 0 {
		avgLatency = math.Round((totalLatency/float64(latencySamples))*100) / 100
	}
	errPct := 0.0
	if total > 0 {
		errPct = math.Round((float64(error5xx)/float64(total))*10000) / 100
	}

	activeWorkers := make([]string, 0, len(activeSet))
	for w := range activeSet {
		activeWorkers = append(activeWorkers, w)
	}
	slices.Sort(activeWorkers)

	recent := parsed
	if len(recent) > recentLimit {
		recent = recent[:recentLimit]
	}

	return MonitorSnapshot{
		TotalRequests:      total,
		ActiveWorkers:      activeWorkers,
		ActiveWorkerCount:  len(activeWorkers),
		AvgLatencyMs:       avgLatency,
		Error5xxPercent:    errPct,
		WorkerDistribution: dist,
		RecentLogs:         recent,
	}
}

func readLastLines(filePath string, maxLines int, maxBytes int64) ([]string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("gagal membuka file log upstream: %w", err)
	}
	defer func() {
		_ = f.Close()
	}()

	stat, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("gagal membaca stat file log upstream: %w", err)
	}

	offset := stat.Size()
	var bytesRead int64
	var remainder []byte
	lines := make([]string, 0, maxLines)

	for offset > 0 && len(lines) < maxLines && bytesRead < maxBytes {
		readSize := int64(chunkSize)
		if offset < readSize {
			readSize = offset
		}
		offset -= readSize
		bytesRead += readSize

		buf := make([]byte, readSize)
		n, readErr := f.ReadAt(buf, offset)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return nil, fmt.Errorf("gagal membaca chunk file log upstream: %w", readErr)
		}

		data := append(buf[:n], remainder...)
		parts := bytes.Split(data, []byte{'\n'})
		remainder = parts[0]

		for i := len(parts) - 1; i >= 1 && len(lines) < maxLines; i-- {
			if len(bytes.TrimSpace(parts[i])) > 0 {
				lines = append(lines, string(parts[i]))
			}
		}
	}

	if offset == 0 && len(lines) < maxLines && len(bytes.TrimSpace(remainder)) > 0 {
		lines = append(lines, string(remainder))
	}
	return lines, nil
}

type jsonUpstreamLog struct {
	Timestamp   string  `json:"timestamp"`
	Time        string  `json:"time"`
	Worker      string  `json:"worker"`
	Upstream    string  `json:"upstream"`
	Status      int     `json:"status"`
	LatencyMs   float64 `json:"latency_ms"`
	RequestTime float64 `json:"request_time"`
	Method      string  `json:"method"`
	Path        string  `json:"path"`
}

func parseLine(line string, workerMap map[string]string) LogEntry {
	if strings.HasPrefix(line, "{") {
		var jl jsonUpstreamLog
		if err := json.Unmarshal([]byte(line), &jl); err == nil {
			ts := jl.Timestamp
			if ts == "" {
				ts = jl.Time
			}
			worker := jl.Worker
			if worker == "" {
				worker = jl.Upstream
			}
			lat := jl.LatencyMs
			if lat == 0 && jl.RequestTime > 0 {
				lat = math.Round(jl.RequestTime*100000) / 100
			}
			return LogEntry{
				Timestamp: ts,
				Worker:    resolveWorker(worker, workerMap),
				Status:    jl.Status,
				LatencyMs: lat,
				Method:    jl.Method,
				Path:      jl.Path,
			}
		}
	}

	entry := LogEntry{Raw: line}
	for _, token := range strings.Fields(line) {
		k, v, ok := strings.Cut(token, "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		switch k {
		case "time", "ts", "timestamp":
			entry.Timestamp = v
		case "worker", "upstream":
			entry.Worker = resolveWorker(v, workerMap)
		case "status":
			if status, err := strconv.Atoi(v); err == nil {
				entry.Status = status
			}
		case "latency_ms":
			if ms, err := strconv.ParseFloat(v, 64); err == nil {
				entry.LatencyMs = ms
			}
		case "request_time", "rt":
			if sec, err := strconv.ParseFloat(v, 64); err == nil {
				entry.LatencyMs = math.Round(sec*100000) / 100
			}
		case "method":
			entry.Method = v
		case "path", "uri":
			entry.Path = v
		}
	}
	return entry
}

func resolveWorker(raw string, workerMap map[string]string) string {
	trimmed := strings.TrimSpace(raw)
	// Strip port jika upstream berformat "172.22.0.10:80"
	host := trimmed
	if h, _, ok := strings.Cut(trimmed, ":"); ok && h != "" {
		host = h
	}
	if mapped, ok := workerMap[host]; ok {
		return mapped
	}
	if mapped, ok := workerMap[trimmed]; ok {
		return mapped
	}
	lower := strings.ToLower(trimmed)
	for _, w := range defaultWorkers {
		if strings.Contains(lower, w) {
			return w
		}
	}
	return trimmed
}

func isMappedWorker(worker string, workerMap map[string]string) bool {
	for _, v := range workerMap {
		if v == worker {
			return true
		}
	}
	return false
}
