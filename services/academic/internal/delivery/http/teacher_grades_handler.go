package http

import (
	"context"
	"strings"

	"github.com/gofiber/fiber/v2"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

// TeacherGradesRepository mendefinisikan operasi DB input & koreksi nilai ujian langsung oleh Guru.
type TeacherGradesRepository interface {
	TeacherTeachesClassSubject(ctx context.Context, teacherID, classID, subjectID string) (bool, error)
	FindExamGradeScope(ctx context.Context, id string) (classID, subjectID string, err error)
	ListTeacherExamGrades(ctx context.Context, teacherID string, bypassScope bool, classID, subjectID, academicYear string, semester int, examType string) ([]acadpg.TeacherExamGradeRecord, error)
	BulkUpsertExamGrades(ctx context.Context, recordedBy string, rows []acadpg.ExamGradeRow) (int, error)
	UpdateExamGrade(ctx context.Context, id, recordedBy string, score float64, notes *string) (acadpg.TeacherExamGradeRecord, error)
}

// RegisterTeacherGradesRoutes memasang endpoint GET/POST/PATCH /api/v1/teacher/exam-grades.
func RegisterTeacherGradesRoutes(app *fiber.App, requireAuth fiber.Handler, repo TeacherGradesRepository) {
	teacher := app.Group("/api/v1/teacher", requireAuth)

	teacher.Get("/exam-grades", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		bypass := p.HasPermission("curriculum.manage") || p.HasPermission("*")
		classID := strings.TrimSpace(c.Query("classId"))
		subjectID := strings.TrimSpace(c.Query("subjectId"))

		if !bypass && classID != "" && subjectID != "" {
			teaches, err := repo.TeacherTeachesClassSubject(c.UserContext(), p.ID, classID, subjectID)
			if err != nil {
				return response.Error(c, fiber.StatusInternalServerError, "TEACHER_SCOPE_ERROR", "Gagal memverifikasi penugasan mengajar guru.")
			}
			if !teaches {
				return response.Error(c, fiber.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki jadwal mengajar pada kelas dan mata pelajaran tersebut.")
			}
		}

		academicYear, semester, examType, ok := parseGradeFilter(c)
		if !ok {
			return nil
		}
		items, err := repo.ListTeacherExamGrades(c.UserContext(), p.ID, bypass, classID, subjectID, academicYear, semester, examType)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_GRADES_LIST_ERROR", "Gagal memuat daftar nilai ujian guru.")
		}
		return response.OK(c, items)
	})

	teacher.Post("/exam-grades", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		bypass := p.HasPermission("curriculum.manage") || p.HasPermission("*")

		var body struct {
			Items []acadpg.ExamGradeRow `json:"items"`
			acadpg.ExamGradeRow
		}
		if err := c.BodyParser(&body); err != nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Format payload nilai ujian tidak valid.")
		}

		rows := body.Items
		if len(rows) == 0 && body.StudentProfileID != "" {
			rows = []acadpg.ExamGradeRow{body.ExamGradeRow}
		}
		if len(rows) == 0 {
			return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Payload nilai ujian tidak boleh kosong.")
		}
		if len(rows) > 200 {
			return response.Error(c, fiber.StatusBadRequest, "BATCH_TOO_LARGE", "Maksimal 200 baris per input nilai guru.")
		}

		seenScope := make(map[string]bool)
		normalized := make([]acadpg.ExamGradeRow, 0, len(rows))
		for _, item := range rows {
			// Warisi field header batch bila tidak diisi ulang per item
			if item.ClassID == "" {
				item.ClassID = body.ClassID
			}
			if item.SubjectID == "" {
				item.SubjectID = body.SubjectID
			}
			if item.AcademicYear == "" {
				item.AcademicYear = body.AcademicYear
			}
			if item.Semester == 0 {
				item.Semester = body.Semester
			}
			if item.ExamType == "" {
				item.ExamType = body.ExamType
			}
			item.ExamType = strings.ToUpper(strings.TrimSpace(item.ExamType))
			item.StudentProfileID = strings.TrimSpace(item.StudentProfileID)
			item.SubjectID = strings.TrimSpace(item.SubjectID)
			item.ClassID = strings.TrimSpace(item.ClassID)
			item.AcademicYear = strings.TrimSpace(item.AcademicYear)

			if item.StudentProfileID == "" || item.SubjectID == "" || item.ClassID == "" || item.AcademicYear == "" {
				return response.Error(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "studentProfileId, subjectId, classId, dan academicYear wajib diisi.")
			}
			if item.Semester != 1 && item.Semester != 2 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_SEMESTER", "semester harus bernilai 1 atau 2.")
			}
			if !validExamTypes[item.ExamType] {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_EXAM_TYPE", "examType harus PTS, UTS, PAS, PAT, UAS, atau TUGAS.")
			}
			if item.Score < 0 || item.Score > 100 {
				return response.Error(c, fiber.StatusBadRequest, "INVALID_SCORE", "score harus berada di antara 0 sampai 100.")
			}

			if !bypass {
				scopeKey := item.ClassID + "|" + item.SubjectID
				if !seenScope[scopeKey] {
					teaches, err := repo.TeacherTeachesClassSubject(c.UserContext(), p.ID, item.ClassID, item.SubjectID)
					if err != nil {
						return response.Error(c, fiber.StatusInternalServerError, "TEACHER_SCOPE_ERROR", "Gagal memverifikasi penugasan mengajar guru.")
					}
					if !teaches {
						return response.Error(c, fiber.StatusForbidden, "FORBIDDEN", "Anda tidak berwenang menginput nilai untuk kelas dan mata pelajaran ini.")
					}
					seenScope[scopeKey] = true
				}
			}
			normalized = append(normalized, item)
		}

		inserted, err := repo.BulkUpsertExamGrades(c.UserContext(), p.ID, normalized)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_GRADES_SAVE_ERROR", "Gagal menyimpan nilai ujian.")
		}
		return response.Success(c, fiber.StatusCreated, fiber.Map{"inserted": inserted}, nil)
	})

	teacher.Patch("/exam-grades/:id", func(c *fiber.Ctx) error {
		p, _ := sharedmw.CurrentPrincipal(c)
		bypass := p.HasPermission("curriculum.manage") || p.HasPermission("*")

		var body struct {
			Score *float64 `json:"score"`
			Notes *string  `json:"notes"`
		}
		if err := c.BodyParser(&body); err != nil || body.Score == nil {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_JSON", "Field score wajib diisi.")
		}
		if *body.Score < 0 || *body.Score > 100 {
			return response.Error(c, fiber.StatusBadRequest, "INVALID_SCORE", "score harus berada di antara 0 sampai 100.")
		}

		classID, subjectID, err := repo.FindExamGradeScope(c.UserContext(), c.Params("id"))
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "EXAM_GRADE_NOT_FOUND", "Data nilai ujian tidak ditemukan.")
		}
		if !bypass {
			teaches, checkErr := repo.TeacherTeachesClassSubject(c.UserContext(), p.ID, classID, subjectID)
			if checkErr != nil {
				return response.Error(c, fiber.StatusInternalServerError, "TEACHER_SCOPE_ERROR", "Gagal memverifikasi penugasan mengajar guru.")
			}
			if !teaches {
				return response.Error(c, fiber.StatusForbidden, "FORBIDDEN", "Anda tidak berwenang mengoreksi nilai untuk kelas dan mata pelajaran ini.")
			}
		}

		updated, err := repo.UpdateExamGrade(c.UserContext(), c.Params("id"), p.ID, *body.Score, body.Notes)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "TEACHER_GRADE_UPDATE_ERROR", "Gagal memperbarui nilai ujian.")
		}
		return response.OK(c, updated)
	})
}
