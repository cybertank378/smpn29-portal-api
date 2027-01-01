package csvutil

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
)

// SanitizeCell menetralkan potensi CSV Formula Injection (OWASP) pada sel yang diawali
// '=', '+', '-', '@', '\t', atau '\r' dengan awalan tanda petik tunggal.
func SanitizeCell(val string) string {
	if val == "" {
		return ""
	}
	switch val[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + val
	default:
		return val
	}
}

// Encode menyusun dokumen CSV UTF-8 dengan sanitasi formula injection pada setiap baris data.
func Encode(headers []string, rows [][]string) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	if err := w.Write(headers); err != nil {
		return nil, fmt.Errorf("gagal menulis header CSV: %w", err)
	}
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, cell := range row {
			safe[i] = SanitizeCell(strings.ReplaceAll(cell, "\x00", ""))
		}
		if err := w.Write(safe); err != nil {
			return nil, fmt.Errorf("gagal menulis baris CSV: %w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("gagal menyelesaikan stream CSV: %w", err)
	}
	return buf.Bytes(), nil
}
