package http

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

const (
	asyncJobsQueueName  = "queue:jobs:async"
	jobGenerateRaporPDF = "GENERATE_RAPOR_PDF"
)

// AsyncJobQueue adalah kontrak antrean asinkron Redis tanpa mengimpor services/worker.
type AsyncJobQueue interface {
	Push(ctx context.Context, queue string, raw []byte) error
}

// CurriculumControlRepository mendefinisikan operasi publikasi e-Rapor dan monitoring kurikulum.
type CurriculumControlRepository interface {
	PublishReportCards(ctx context.Context, academicYear string, semester int, classID string) (int64, error)
	GetJournalCompliance(ctx context.Context, dateFrom, dateTo, teacherID string) ([]acadpg.JournalComplianceRow, error)
	GetCurriculumOverview(ctx context.Context) (acadpg.CurriculumOverview, error)
}

// RegisterCurriculumControlRoutes mendaftarkan endpoint kontrol e-Rapor & monitoring pembelajaran Wakasek Kurikulum.
func RegisterCurriculumControlRoutes(app *fiber.App, requireAuth fiber.Handler, repo CurriculumControlRepository, queue AsyncJobQueue) {
	curr := app.Group("/api/v1/curriculum", requireAuth, sharedmw.RequirePermission("curriculum.manage"))

	curr.Patch("/report-cards/publish", func(c *fiber.Ctx) error {
		var body struct {
			AcademicYear string `json:"academicYear"`
			Semester     int    `json:"semester"`
			ClassID      string `json:"classId"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format payload publikasi e-Rapor tidak valid.")
		}
		body.AcademicYear = strings.TrimSpace(body.AcademicYear)
		body.ClassID = strings.TrimSpace(body.ClassID)
		if body.AcademicYear == "" || (body.Semester != 1 && body.Semester != 2) {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "academicYear dan semester (1 atau 2) wajib diisi.")
		}
		published, err := repo.PublishReportCards(c.UserContext(), body.AcademicYear, body.Semester, body.ClassID)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "RAPOR_PUBLISH_ERROR", "Gagal mempublikasikan e-Rapor.")
		}
		return response.OK(c, fiber.Map{
			"academicYear": body.AcademicYear,
			"semester":     body.Semester,
			"classId":      body.ClassID,
			"published":    published,
		})
	})

	curr.Post("/report-cards/generate-pdf", func(c *fiber.Ctx) error {
		if queue == nil {
			return response.Error(c, fiber.StatusServiceUnavailable, "QUEUE_UNAVAILABLE", "Antrean Redis worker belum tersedia.")
		}
		var body struct {
			StudentID    string `json:"studentId"`
			ClassID      string `json:"classId"`
			AcademicYear string `json:"academicYear"`
			Semester     int    `json:"semester"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format permintaan generate PDF e-Rapor tidak valid.")
		}
		body.StudentID = strings.TrimSpace(body.StudentID)
		body.ClassID = strings.TrimSpace(body.ClassID)
		body.AcademicYear = strings.TrimSpace(body.AcademicYear)
		if (body.StudentID == "" && body.ClassID == "") || (body.Semester != 1 && body.Semester != 2) {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Wajib mengisi studentId atau classId, serta semester (1 atau 2).")
		}

		semesterLabel := strconv.Itoa(body.Semester)
		if body.AcademicYear != "" {
			semesterLabel = body.AcademicYear + "-" + semesterLabel
		}
		jobID := fmt.Sprintf("rapor-pdf-%d", time.Now().UnixNano())
		payload := map[string]any{
			"studentId":    body.StudentID,
			"classId":      body.ClassID,
			"academicYear": body.AcademicYear,
			"semester":     semesterLabel,
		}
		raw, err := json.Marshal(map[string]any{
			"id":       jobID,
			"type":     jobGenerateRaporPDF,
			"payload":  payload,
			"attempts": 0,
		})
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "JOB_ENCODE_ERROR", "Gagal menyiapkan payload job PDF e-Rapor.")
		}
		if err := queue.Push(c.UserContext(), asyncJobsQueueName, raw); err != nil {
			return response.Error(c, fiber.StatusServiceUnavailable, "QUEUE_PUSH_ERROR", "Gagal mendorong job GENERATE_RAPOR_PDF ke antrean Redis.")
		}
		return response.Success(c, fiber.StatusAccepted, fiber.Map{
			"queued": true,
			"jobId":  jobID,
		}, nil)
	})

	curr.Get("/journals/compliance", func(c *fiber.Ctx) error {
		dateFrom := strings.TrimSpace(c.Query("dateFrom"))
		dateTo := strings.TrimSpace(c.Query("dateTo"))
		if (dateFrom != "" && !isValidISODate(dateFrom)) || (dateTo != "" && !isValidISODate(dateTo)) {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Format dateFrom dan dateTo harus YYYY-MM-DD.")
		}
		items, err := repo.GetJournalCompliance(c.UserContext(), dateFrom, dateTo, strings.TrimSpace(c.Query("teacherId")))
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "JOURNAL_COMPLIANCE_ERROR", "Gagal memuat rekap kepatuhan jurnal mengajar.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items), "dateFrom": dateFrom, "dateTo": dateTo})
	})

	curr.Get("/overview", func(c *fiber.Ctx) error {
		ov, err := repo.GetCurriculumOverview(c.UserContext())
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CURRICULUM_OVERVIEW_ERROR", "Gagal memuat ringkasan dashboard kurikulum.")
		}
		return response.OK(c, ov)
	})
}
