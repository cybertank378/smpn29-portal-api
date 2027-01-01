package logreader

import "testing"

// TestParseLineAndResolveWorker_Whitebox menguji fungsi internal parser log (whitebox)
// menggunakan pola AAA (Arrange, Act, Assert) untuk kasus positif dan negatif.
func TestParseLineAndResolveWorker_Whitebox(t *testing.T) {
	workerMap := map[string]string{
		"172.22.0.11": "smpn29-lms1",
		"172.22.0.12": "smpn29-lms2",
	}

	t.Run("Positive_ResolvesUpstreamIPWithPort", func(t *testing.T) {
		// Arrange
		raw := "172.22.0.11:80"

		// Act
		worker := resolveWorker(raw, workerMap)

		// Assert
		if worker != "smpn29-lms1" {
			t.Fatalf("diharapkan smpn29-lms1, dapat %q", worker)
		}
	})

	t.Run("Positive_ParsesJSONLineAndConvertsRequestTimeToMs", func(t *testing.T) {
		// Arrange
		line := `{"time":"2027-01-01T08:00:00Z","upstream":"172.22.0.12:80","status":200,"request_time":0.25,"method":"GET","path":"/course"}`

		// Act
		entry := parseLine(line, workerMap)

		// Assert
		if entry.Worker != "smpn29-lms2" || entry.Status != 200 || entry.LatencyMs != 250 {
			t.Fatalf("hasil parse tidak sesuai: %+v", entry)
		}
	})

	t.Run("Negative_MalformedLinePreservesRawWithoutPanic", func(t *testing.T) {
		// Arrange
		line := "{invalid-json-line"

		// Act
		entry := parseLine(line, workerMap)

		// Assert
		if entry.Raw != line || entry.Status != 0 || entry.Worker != "" {
			t.Fatalf("baris rusak seharusnya disimpan di Raw tanpa status/worker: %+v", entry)
		}
	})

	t.Run("Negative_UnknownIPFallsBackToTrimmedValue", func(t *testing.T) {
		// Arrange
		raw := " 10.10.10.99 "

		// Act
		worker := resolveWorker(raw, workerMap)

		// Assert
		if worker != "10.10.10.99" {
			t.Fatalf("IP tidak dikenal seharusnya dikembalikan apa adanya, dapat %q", worker)
		}
	})
}
