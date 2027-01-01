package csvutil_test

import (
	"strings"
	"testing"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/csvutil"
)

// TestCSVUtil_Blackbox menguji sanitasi CSV Formula Injection (AAA, positive & negative cases).
func TestCSVUtil_Blackbox(t *testing.T) {
	t.Run("Positive_PreservesNormalText", func(t *testing.T) {
		// Arrange
		input := "Budi Santoso"

		// Act
		got := csvutil.SanitizeCell(input)

		// Assert
		if got != "Budi Santoso" {
			t.Fatalf("teks normal tidak boleh berubah, dapat %q", got)
		}
	})

	t.Run("Negative_NeutralizesFormulaInjectionPrefixes", func(t *testing.T) {
		// Arrange
		cases := []string{"=CMD|' /C calc'!A0", "+1+1", "-2+3", "@SUM(A1:A2)"}

		// Act & Assert
		for _, tc := range cases {
			got := csvutil.SanitizeCell(tc)
			if !strings.HasPrefix(got, "'") {
				t.Fatalf("sel berbahaya %q seharusnya diawali petik tunggal, dapat %q", tc, got)
			}
		}
	})

	t.Run("Positive_EncodesCSVWithHeadersAndSanitizedRows", func(t *testing.T) {
		// Arrange
		headers := []string{"Nama", "Catatan"}
		rows := [][]string{{"Ani", "=1+1"}}

		// Act
		out, err := csvutil.Encode(headers, rows)

		// Assert
		if err != nil {
			t.Fatalf("Encode gagal: %v", err)
		}
		text := string(out)
		if !strings.Contains(text, "Nama,Catatan") || !strings.Contains(text, "Ani,'=1+1") {
			t.Fatalf("output CSV tidak sesuai: %q", text)
		}
	})
}
