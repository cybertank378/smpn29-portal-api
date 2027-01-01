package http

import (
	"fmt"
	"mime"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/csvutil"
	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

const maxBulkRows = 1000

var validExamTypes = map[string]bool{
	"PTS": true, "UTS": true, "PAS": true, "PAT": true, "UAS": true, "TUGAS": true,
}

// RegisterReportsRoutes memasang endpoint bulk import nilai ujian dan ekspor laporan bulanan/semester/ujian.
func RegisterReportsRoutes(app *fiber.App, requireAuth fiber.Handler, repo *acadpg.Repository) {
	api := app.Group("/api/v1", requireAuth)

	// Bulk import nilai ujian (PTS/UTS/PAS/PAT/UAS)
	api.Post("/curriculum/exam-grades/import", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			Items []acadpg.ExamGradeRow `json:"items"`
		}
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data import nilai ujian tidak valid.")
		}
		if len(body.Items) == 0 {
			return writeError(c, fiber.StatusBadRequest, "EMPTY_BATCH", "Daftar nilai ujian tidak boleh kosong.")
		}
		if len(body.Items) > maxBulkRows {
			return writeError(c, fiber.StatusBadRequest, "BATCH_TOO_LARGE", "Maksimal 1.000 baris per permintaan import.")
		}

		valid := make([]acadpg.ExamGradeRow, 0, len(body.Items))
		errs := make([]string, 0)
		for i, item := range body.Items {
			item.ExamType = strings.ToUpper(strings.TrimSpace(item.ExamType))
			if item.StudentProfileID == "" || item.SubjectID == "" || item.ClassID == "" || item.AcademicYear == "" {
				errs = append(errs, fmt.Sprintf("baris %d: ID siswa, mapel, kelas, dan tahun ajaran wajib diisi", i+1))
				continue
			}
			if item.Semester != 1 && item.Semester != 2 {
				errs = append(errs, fmt.Sprintf("baris %d: semester harus 1 atau 2", i+1))
				continue
			}
			if !validExamTypes[item.ExamType] {
				errs = append(errs, fmt.Sprintf("baris %d: examType tidak valid (%s)", i+1, item.ExamType))
				continue
			}
			if item.Score < 0 || item.Score > 100 {
				errs = append(errs, fmt.Sprintf("baris %d: nilai harus di antara 0–100", i+1))
				continue
			}
			valid = append(valid, item)
		}

		inserted, err := repo.BulkUpsertExamGrades(c.UserContext(), p.ID, valid)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "IMPORT_GRADES_ERROR", "Gagal memproses import nilai ujian.")
		}
		return writeOK(c, fiber.Map{
			"inserted": inserted,
			"failed":   len(errs),
			"errors":   errs,
		})
	})

	// Laporan Presensi Bulanan (JSON / CSV)
	api.Get("/reports/attendance/monthly", func(c *fiber.Ctx) error {
		now := time.Now()
		year, err := strconv.Atoi(c.Query("year", strconv.Itoa(now.Year())))
		if err != nil || year < 2000 || year > 2100 {
			return writeError(c, fiber.StatusBadRequest, "INVALID_YEAR", "Parameter year tidak valid.")
		}
		month, err := strconv.Atoi(c.Query("month", strconv.Itoa(int(now.Month()))))
		if err != nil || month < 1 || month > 12 {
			return writeError(c, fiber.StatusBadRequest, "INVALID_MONTH", "Parameter month harus 1–12.")
		}
		classID := strings.TrimSpace(c.Query("classId"))

		rows, err := repo.GetMonthlyAttendanceReport(c.UserContext(), year, month, classID)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "REPORT_MONTHLY_ERROR", "Gagal memuat laporan presensi bulanan.")
		}
		if strings.EqualFold(c.Query("format"), "csv") {
			return sendAttendanceCSV(c, fmt.Sprintf("laporan-presensi-%04d-%02d.csv", year, month), rows)
		}
		return writeOK(c, rows)
	})

	// Laporan Presensi Semester (JSON / CSV)
	api.Get("/reports/attendance/semester", func(c *fiber.Ctx) error {
		academicYear := strings.TrimSpace(c.Query("academicYear"))
		semester, err := strconv.Atoi(c.Query("semester", "1"))
		if err != nil || (semester != 1 && semester != 2) {
			return writeError(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "Parameter semester harus 1 atau 2.")
		}
		startDate, endDate, ok := semesterDateRange(academicYear, semester)
		if !ok {
			return writeError(c, fiber.StatusBadRequest, "INVALID_ACADEMIC_YEAR", "Format academicYear harus YYYY/YYYY (contoh: 2026/2027).")
		}
		classID := strings.TrimSpace(c.Query("classId"))

		rows, err := repo.GetSemesterAttendanceReport(c.UserContext(), startDate, endDate, classID)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "REPORT_SEMESTER_ERROR", "Gagal memuat laporan presensi semester.")
		}
		if strings.EqualFold(c.Query("format"), "csv") {
			safeYear := strings.ReplaceAll(academicYear, "/", "-")
			return sendAttendanceCSV(c, fmt.Sprintf("laporan-presensi-sem%d-%s.csv", semester, safeYear), rows)
		}
		return writeOK(c, rows)
	})

	// Laporan Nilai Ujian Tengah Semester (PTS/UTS) & Semester (PAS/PAT/UAS) (JSON / CSV)
	api.Get("/reports/grades", func(c *fiber.Ctx) error {
		academicYear := strings.TrimSpace(c.Query("academicYear"))
		semester := 0
		if raw := strings.TrimSpace(c.Query("semester")); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || (parsed != 1 && parsed != 2) {
				return writeError(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "Parameter semester harus 1 atau 2.")
			}
			semester = parsed
		}
		examType := strings.ToUpper(strings.TrimSpace(c.Query("examType")))
		if examType != "" && !validExamTypes[examType] {
			return writeError(c, fiber.StatusBadRequest, "INVALID_EXAM_TYPE", "Parameter examType harus PTS, UTS, PAS, PAT, UAS, atau TUGAS.")
		}
		classID := strings.TrimSpace(c.Query("classId"))

		rows, err := repo.GetExamGradesReport(c.UserContext(), academicYear, semester, examType, classID)
		if err != nil {
			return writeError(c, fiber.StatusInternalServerError, "REPORT_GRADES_ERROR", "Gagal memuat laporan nilai ujian.")
		}
		if strings.EqualFold(c.Query("format"), "csv") {
			headers := []string{"NIS", "Nama Siswa", "Kelas", "Mata Pelajaran", "Tahun Ajaran", "Semester", "Jenis Ujian", "Nilai", "Catatan"}
			dataRows := make([][]string, 0, len(rows))
			for _, g := range rows {
				notes := ""
				if g.Notes != nil {
					notes = *g.Notes
				}
				dataRows = append(dataRows, []string{
					g.NIS, g.StudentName, g.ClassName, g.SubjectName,
					g.AcademicYear, strconv.Itoa(g.Semester), g.ExamType,
					fmt.Sprintf("%.2f", g.Score), notes,
				})
			}
			payload, encErr := csvutil.Encode(headers, dataRows)
			if encErr != nil {
				return writeError(c, fiber.StatusInternalServerError, "CSV_ENCODE_ERROR", "Gagal membuat file CSV laporan nilai.")
			}
			filename := "laporan-nilai-ujian.csv"
			if examType != "" {
				filename = fmt.Sprintf("laporan-nilai-%s.csv", strings.ToLower(examType))
			}
			return sendCSVAttachment(c, filename, payload)
		}
		return writeOK(c, rows)
	})
}

func sendAttendanceCSV(c *fiber.Ctx, filename string, rows []acadpg.AttendanceReportRow) error {
	headers := []string{"NIS", "Nama Siswa", "Kelas", "Hadir", "Terlambat", "Sakit", "Izin", "Alpha"}
	dataRows := make([][]string, 0, len(rows))
	for _, r := range rows {
		dataRows = append(dataRows, []string{
			r.NIS, r.StudentName, r.ClassName,
			strconv.FormatInt(r.Present, 10),
			strconv.FormatInt(r.Late, 10),
			strconv.FormatInt(r.Sick, 10),
			strconv.FormatInt(r.Permission, 10),
			strconv.FormatInt(r.Absent, 10),
		})
	}
	payload, err := csvutil.Encode(headers, dataRows)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "CSV_ENCODE_ERROR", "Gagal membuat file CSV laporan presensi.")
	}
	return sendCSVAttachment(c, filename, payload)
}

func sendCSVAttachment(c *fiber.Ctx, filename string, payload []byte) error {
	c.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
	if disp := mime.FormatMediaType("attachment", map[string]string{"filename": filename}); disp != "" {
		c.Set(fiber.HeaderContentDisposition, disp)
	}
	c.Set("Cache-Control", "private, no-store")
	return c.Send(payload)
}

func semesterDateRange(academicYear string, semester int) (string, string, bool) {
	parts := strings.Split(academicYear, "/")
	if len(parts) != 2 {
		return "", "", false
	}
	y1, err1 := strconv.Atoi(parts[0])
	y2, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || y1 < 2000 || y2 != y1+1 {
		return "", "", false
	}
	if semester == 1 {
		return fmt.Sprintf("%04d-07-01", y1), fmt.Sprintf("%04d-12-31", y1), true
	}
	return fmt.Sprintf("%04d-01-01", y2), fmt.Sprintf("%04d-06-30", y2), true
}
