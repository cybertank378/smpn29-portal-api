package logreader

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDynamicWorkerIPMappingAndReverseTail(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "moodle_upstream.log")
	content := "" +
		`{"timestamp":"2027-01-01T07:00:01Z","upstream":"172.22.0.10:80","status":200,"latency_ms":100,"method":"GET","path":"/"}` + "\n" +
		`time=2027-01-01T07:00:02Z upstream=172.22.0.11:80 status=502 request_time=0.500 method=GET path=/mod/quiz` + "\n" +
		`{"timestamp":"2027-01-01T07:00:03Z","upstream":"172.22.0.12","status":200,"latency_ms":150,"method":"GET","path":"/my"}` + "\n"

	if err := os.WriteFile(logFile, []byte(content), 0o600); err != nil {
		t.Fatalf("gagal menulis file log uji: %v", err)
	}

	workerMap := ParseWorkerMap("172.22.0.10=smpn29-lms1,172.22.0.11=smpn29-lms2,172.22.0.12=smpn29-lms3")
	snap, err := ReadTailMetrics(logFile, workerMap, 50)
	if err != nil {
		t.Fatalf("ReadTailMetrics gagal: %v", err)
	}
	if snap.TotalRequests != 3 {
		t.Fatalf("diharapkan 3 request, dapat %d", snap.TotalRequests)
	}
	if snap.ActiveWorkerCount != 3 {
		t.Fatalf("diharapkan 3 worker aktif, dapat %d (%v)", snap.ActiveWorkerCount, snap.ActiveWorkers)
	}
	if snap.WorkerDistribution["smpn29-lms1"] != 1 || snap.WorkerDistribution["smpn29-lms2"] != 1 || snap.WorkerDistribution["smpn29-lms3"] != 1 {
		t.Fatalf("mapping IP worker tidak sesuai: %+v", snap.WorkerDistribution)
	}
	if snap.Error5xxPercent != 33.33 {
		t.Fatalf("diharapkan error 5xx 33.33%%, dapat %.2f", snap.Error5xxPercent)
	}
	if snap.RecentLogs[0].Worker != "smpn29-lms3" {
		t.Fatalf("log pertama seharusnya terbaru (smpn29-lms3), dapat %s", snap.RecentLogs[0].Worker)
	}

	// Uji graceful handling ketika file belum ada & format colon WORKER_IP_MAP
	colonMap := ParseWorkerMap("172.22.0.11:smpn29-lms1,172.22.0.12:smpn29-lms2")
	if colonMap["172.22.0.11"] != "smpn29-lms1" || colonMap["172.22.0.12"] != "smpn29-lms2" {
		t.Fatalf("parsing colon WORKER_IP_MAP gagal: %+v", colonMap)
	}
	missingSnap, err := ReadTailMetrics(filepath.Join(dir, "missing.log"), colonMap, 50)
	if err != nil || missingSnap.TotalRequests != 0 {
		t.Fatalf("file belum ada seharusnya mengembalikan snapshot kosong tanpa error: err=%v snap=%+v", err, missingSnap)
	}
}

func TestReverseReader_LargeFile_BoundedRead(t *testing.T) {
	// Arrange: buat file log > 10 MB untuk memverifikasi pembacaan mundur cepat & terbatas memori
	dir := t.TempDir()
	logFile := filepath.Join(dir, "large_moodle_upstream.log")
	f, err := os.Create(logFile)
	if err != nil {
		t.Fatalf("gagal membuat file log besar: %v", err)
	}

	line := []byte(`{"timestamp":"2027-01-01T07:00:01Z","upstream":"172.22.0.10:80","status":200,"latency_ms":95,"method":"GET","path":"/mod/quiz/view.php"}` + "\n")
	for range 80000 { // ~10.8 MB
		if _, wErr := f.Write(line); wErr != nil {
			_ = f.Close()
			t.Fatalf("gagal menulis baris log: %v", wErr)
		}
	}
	// Tambahkan baris terbaru dengan IP worker berbeda di EOF
	tailLine := []byte(`{"timestamp":"2027-01-01T08:00:00Z","upstream":"172.22.0.12:80","status":503,"latency_ms":420,"method":"POST","path":"/mod/quiz/processattempt.php"}` + "\n")
	if _, wErr := f.Write(tailLine); wErr != nil {
		_ = f.Close()
		t.Fatalf("gagal menulis tail log: %v", wErr)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("gagal menutup file log besar: %v", err)
	}

	workerMap := ParseWorkerMap("172.22.0.10=smpn29-lms1,172.22.0.12=smpn29-lms3")

	// Act
	snap, err := ReadTailMetrics(logFile, workerMap, 50)

	// Assert
	if err != nil {
		t.Fatalf("ReadTailMetrics gagal pada file besar: %v", err)
	}
	if snap.TotalRequests == 0 || snap.TotalRequests >= 80000 {
		t.Fatalf("pembacaan seharusnya terbatas dari EOF, bukan seluruh file: total=%d", snap.TotalRequests)
	}
	if len(snap.RecentLogs) == 0 || snap.RecentLogs[0].Worker != "smpn29-lms3" || snap.RecentLogs[0].Status != 503 {
		t.Fatalf("baris terbaru dari EOF tidak sesuai: %+v", snap.RecentLogs[0])
	}
}
