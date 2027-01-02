package http

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

var validAttendanceStatuses = map[string]bool{
	"PRESENT":    true,
	"LATE":       true,
	"SICK":       true,
	"PERMISSION": true,
	"ABSENT":     true,
}

// TeacherDocsAttendanceRepository mendefinisikan operasi perangkat ajar & presensi batch guru.
type TeacherDocsAttendanceRepository interface {
	IsTeacherAssignedToClass(ctx context.Context, teacherID, classID string) (bool, error)
	ListTeacherTeachingDocuments(ctx context.Context, teacherID, status, academicYear string, semester int) ([]acadpg.TeacherTeachingDoc, error)
	UpdateTeacherTeachingDocument(ctx context.Context, id, teacherID, title, docType, fileKey string) (string, error)
	DeleteTeacherTeachingDocument(ctx context.Context, id, teacherID string) error
	ListClassAttendances(ctx context.Context, classID, date string) ([]acadpg.ClassAttendanceEntry, error)
	UpsertClassAttendancesBatch(ctx context.Context, classID, date, recordedBy string, items []acadpg.BatchAttendanceItem) (int, error)
}

// RegisterTeacherDocsAttendanceRoutes mendaftarkan endpoint kelengkapan perangkat ajar dan presensi batch guru.
func RegisterTeacherDocsAttendanceRoutes(app *fiber.App, requireAuth fiber.Handler, repo TeacherDocsAttendanceRepository) {
	teacher := app.Group("/api/v1/teacher", requireAuth)

	// --- Kelengkapan Perangkat Ajar (scoped ke teacher_id = p.ID) ---
	teacher.Get("/teaching-documents", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		status := strings.ToUpper(strings.TrimSpace(c.Query("status")))
		if status != "" && status != "SUBMITTED" && status != "APPROVED" && status != "REJECTED" {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_STATUS", "Parameter status harus SUBMITTED, APPROVED, atau REJECTED.")
		}
		academicYear := strings.TrimSpace(c.Query("academicYear"))
		semester := 0
		if raw := strings.TrimSpace(c.Query("semester")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || (v != 1 && v != 2) {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "Parameter semester harus 1 atau 2.")
			}
			semester = v
		}
		items, err := repo.ListTeacherTeachingDocuments(c.UserContext(), p.ID, status, academicYear, semester)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHING_DOC_LIST_ERROR", "Gagal memuat perangkat ajar guru.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"total": len(items)})
	})

	teacher.Patch("/teaching-documents/:id", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			Title   string `json:"title"`
			DocType string `json:"docType"`
			FileKey string `json:"fileKey"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format data revisi perangkat ajar tidak valid.")
		}
		if strings.TrimSpace(body.Title) == "" && strings.TrimSpace(body.DocType) == "" && strings.TrimSpace(body.FileKey) == "" {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Minimal satu field (title, docType, atau fileKey) wajib diisi.")
		}
		newStatus, err := repo.UpdateTeacherTeachingDocument(c.UserContext(), c.Params("id"), p.ID, body.Title, body.DocType, body.FileKey)
		if err != nil {
			switch {
			case errors.Is(err, acadpg.ErrTeachingDocNotFound):
				return response.Error(c, fiber.StatusNotFound, "TEACHING_DOC_NOT_FOUND", "Perangkat ajar tidak ditemukan.")
			case errors.Is(err, acadpg.ErrTeachingDocApproved):
				return response.Error(c, fiber.StatusBadRequest, "TEACHING_DOC_APPROVED", "Perangkat ajar yang sudah disetujui tidak dapat diubah.")
			default:
				return response.Error(c, fiber.StatusInternalServerError, "TEACHING_DOC_UPDATE_ERROR", "Gagal merevisi perangkat ajar.")
			}
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "status": newStatus, "updated": true})
	})

	teacher.Delete("/teaching-documents/:id", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		if err := repo.DeleteTeacherTeachingDocument(c.UserContext(), c.Params("id"), p.ID); err != nil {
			switch {
			case errors.Is(err, acadpg.ErrTeachingDocNotFound):
				return response.Error(c, fiber.StatusNotFound, "TEACHING_DOC_NOT_FOUND", "Perangkat ajar tidak ditemukan.")
			case errors.Is(err, acadpg.ErrTeachingDocApproved):
				return response.Error(c, fiber.StatusBadRequest, "TEACHING_DOC_APPROVED", "Perangkat ajar yang sudah disetujui tidak dapat dihapus.")
			default:
				return response.Error(c, fiber.StatusInternalServerError, "TEACHING_DOC_DELETE_ERROR", "Gagal menghapus perangkat ajar.")
			}
		}
		return response.OK(c, fiber.Map{"id": c.Params("id"), "deleted": true})
	})

	// --- Presensi Batch & Riwayat Kelas (attendance.write) ---
	teacher.Get("/attendances", sharedmw.RequirePermission("attendance.write"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		classID := strings.TrimSpace(c.Query("classId"))
		date := strings.TrimSpace(c.Query("date"))
		if classID == "" || !isValidISODate(date) {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Query classId dan date (YYYY-MM-DD) wajib diisi.")
		}
		if !p.HasPermission("*") && !p.HasPermission("class.all") {
			assigned, err := repo.IsTeacherAssignedToClass(c.UserContext(), p.ID, classID)
			if err != nil {
				return response.Error(c, fiber.StatusInternalServerError, "TEACHER_CLASS_VERIFY_ERROR", "Gagal memverifikasi penugasan mengajar guru.")
			}
			if !assigned {
				return response.Error(c, fiber.StatusForbidden, "FORBIDDEN_CLASS_ACCESS", "Anda tidak memiliki penugasan mengajar pada kelas ini.")
			}
		}
		items, err := repo.ListClassAttendances(c.UserContext(), classID, date)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_ATTENDANCE_LIST_ERROR", "Gagal memuat daftar presensi kelas.")
		}
		return response.OKWithMeta(c, items, fiber.Map{"classId": classID, "date": date, "total": len(items)})
	})

	teacher.Post("/attendances/batch", sharedmw.RequirePermission("attendance.write"), func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		var body struct {
			ClassID string                       `json:"classId"`
			Date    string                       `json:"date"`
			Items   []acadpg.BatchAttendanceItem `json:"items"`
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format payload presensi batch tidak valid.")
		}
		body.ClassID = strings.TrimSpace(body.ClassID)
		body.Date = strings.TrimSpace(body.Date)
		if body.ClassID == "" || !isValidISODate(body.Date) {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "classId dan date (YYYY-MM-DD) wajib diisi.")
		}
		if len(body.Items) == 0 || len(body.Items) > acadpg.MaxBatchAttendanceItems {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_BATCH_SIZE", "Jumlah items wajib antara 1 hingga 60 siswa per batch.")
		}
		for i := range body.Items {
			body.Items[i].StudentProfileID = strings.TrimSpace(body.Items[i].StudentProfileID)
			body.Items[i].Status = strings.ToUpper(strings.TrimSpace(body.Items[i].Status))
			if body.Items[i].StudentProfileID == "" || !validAttendanceStatuses[body.Items[i].Status] {
				return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Setiap item wajib memiliki studentProfileId dan status presensi yang valid.")
			}
		}
		if !p.HasPermission("*") && !p.HasPermission("class.all") {
			assigned, err := repo.IsTeacherAssignedToClass(c.UserContext(), p.ID, body.ClassID)
			if err != nil {
				return response.Error(c, fiber.StatusInternalServerError, "TEACHER_CLASS_VERIFY_ERROR", "Gagal memverifikasi penugasan mengajar guru.")
			}
			if !assigned {
				return response.Error(c, fiber.StatusForbidden, "FORBIDDEN_CLASS_ACCESS", "Anda tidak memiliki penugasan mengajar pada kelas ini.")
			}
		}
		saved, err := repo.UpsertClassAttendancesBatch(c.UserContext(), body.ClassID, body.Date, p.ID, body.Items)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "BATCH_ATTENDANCE_ERROR", "Gagal menyimpan presensi batch kelas.")
		}
		return response.OK(c, fiber.Map{"classId": body.ClassID, "date": body.Date, "saved": saved})
	})
}

func isValidISODate(s string) bool {
	if len(s) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}
