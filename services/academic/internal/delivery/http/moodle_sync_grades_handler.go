package http

import (
	"encoding/json"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/moodle"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

// RegisterMoodleGradeSyncRoute memasang POST /api/v1/curriculum/exam-grades/sync-moodle
// untuk menarik nilai mentah dari Moodle REST API langsung ke tabel exam_grades.
func RegisterMoodleGradeSyncRoute(app *fiber.App, requireAuth fiber.Handler, repo *acadpg.Repository, moodleClient *moodle.Client) {
	app.Post("/api/v1/curriculum/exam-grades/sync-moodle", requireAuth, func(c *fiber.Ctx) error {
		if moodleClient == nil {
			return writeError(c, fiber.StatusServiceUnavailable, "MOODLE_UNCONFIGURED", "Integrasi Moodle belum dikonfigurasi.")
		}
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			ClassID      string `json:"classId"`
			SubjectID    string `json:"subjectId"`
			AcademicYear string `json:"academicYear"`
			Semester     int    `json:"semester"`
			ExamType     string `json:"examType"`
			// Mapping eksplisit opsional dari studentProfileId -> nilai mentah (bila dipasok client dari response Moodle)
			// atau otomatis dari respons gradereport_user_get_grade_items.
		}
		if err := c.BodyParser(&body); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Format permintaan sync nilai Moodle tidak valid.")
		}
		body.ExamType = strings.ToUpper(strings.TrimSpace(body.ExamType))
		if body.ClassID == "" || body.SubjectID == "" || body.AcademicYear == "" || (body.Semester != 1 && body.Semester != 2) || !validExamTypes[body.ExamType] {
			return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "classId, subjectId, academicYear, semester (1/2), dan examType wajib valid.")
		}

		res, err := moodleClient.GetGrades(c.UserContext())
		if err != nil {
			return writeError(c, fiber.StatusBadGateway, "MOODLE_UNAVAILABLE", "Gagal menarik nilai dari Moodle LMS/CBT.")
		}

		// Parse ringan format standar gradereport_user_get_grade_items (tanpa pengolahan/pembobotan nilai).
		var parsed struct {
			UserGrades []struct {
				UserIDNumber string `json:"useridnumber"`
				GradeItems   []struct {
					GradeRaw *float64 `json:"graderaw"`
				} `json:"gradeitems"`
			} `json:"usergrades"`
		}
		if unmarshalErr := json.Unmarshal(res.Payload, &parsed); unmarshalErr != nil {
			return writeError(c, fiber.StatusBadGateway, "MOODLE_PAYLOAD_INVALID", "Format respons nilai dari Moodle tidak dapat diurai.")
		}

		rows := make([]acadpg.ExamGradeRow, 0, len(parsed.UserGrades))
		skipped := 0
		for _, ug := range parsed.UserGrades {
			if ug.UserIDNumber == "" || len(ug.GradeItems) == 0 || ug.GradeItems[0].GradeRaw == nil {
				skipped++
				continue
			}
			score := *ug.GradeItems[0].GradeRaw
			if score < 0 || score > 100 {
				skipped++
				continue
			}
			rows = append(rows, acadpg.ExamGradeRow{
				StudentProfileID: ug.UserIDNumber,
				SubjectID:        body.SubjectID,
				ClassID:          body.ClassID,
				AcademicYear:     body.AcademicYear,
				Semester:         body.Semester,
				ExamType:         body.ExamType,
				Score:            score,
			})
		}

		inserted, upsertErr := repo.BulkUpsertExamGrades(c.UserContext(), p.ID, rows)
		if upsertErr != nil {
			return writeError(c, fiber.StatusInternalServerError, "SYNC_GRADES_SAVE_ERROR", "Gagal menyimpan hasil tarikan nilai Moodle ke database.")
		}

		return writeOK(c, fiber.Map{
			"synced":  inserted,
			"skipped": skipped,
			"cache":   res.CacheStatus,
		})
	})
}
