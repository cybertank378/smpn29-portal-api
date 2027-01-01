package gateway

import (
	"strings"

	"github.com/gofiber/fiber/v2"
)

const swaggerUIHTML = `<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>SMPN 29 Portal API — Swagger UI</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.ui = SwaggerUIBundle({
      url: "/openapi.json",
      dom_id: "#swagger-ui",
      persistAuthorization: true,
      displayRequestDuration: true,
      docExpansion: "list",
      filter: true,
    });
  </script>
</body>
</html>`

func swaggerUIHandler(c *fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, "text/html; charset=utf-8")
	return c.Status(fiber.StatusOK).SendString(swaggerUIHTML)
}

func openAPIHandler(c *fiber.Ctx) error {
	spec := fiber.Map{
		"openapi": "3.0.3",
		"info": fiber.Map{
			"title":       "SMPN 29 Portal API Gateway",
			"version":     "1.0.0",
			"description": "Agregasi kontrak OpenAPI seluruh microservice smpn29-portal-api untuk smpn29-portal-web.",
		},
		"servers": []fiber.Map{
			{"url": "https://api.smpn29jkt.sch.id", "description": "Production API Gateway"},
		},
		"paths": fiber.Map{
			"/health":                         fiber.Map{"get": fiber.Map{"summary": "Healthcheck gateway & downstream", "responses": fiber.Map{"200": fiber.Map{"description": "Sehat"}, "503": fiber.Map{"description": "Degraded"}}}},
			"/metrics":                        fiber.Map{"get": fiber.Map{"summary": "Prometheus metrics", "responses": fiber.Map{"200": fiber.Map{"description": "text/plain"}}}},
			"/api/v1/auth/login":              fiber.Map{"get": fiber.Map{"summary": "Redirect login SSO OIDC", "responses": fiber.Map{"302": fiber.Map{"description": "Redirect ke IdP"}}}},
			"/api/v1/auth/callback":           fiber.Map{"get": fiber.Map{"summary": "Callback OIDC & terbitkan cookie smpn29_session", "responses": fiber.Map{"302": fiber.Map{"description": "Redirect ke dashboard"}}}},
			"/api/v1/auth/me":                 fiber.Map{"get": fiber.Map{"summary": "Profil AuthUser aktif", "responses": fiber.Map{"200": fiber.Map{"description": "AuthUser", "content": fiber.Map{"application/json": fiber.Map{"schema": fiber.Map{"$ref": "#/components/schemas/AuthUser"}}}}}}},
			"/api/v1/auth/logout":             fiber.Map{"post": fiber.Map{"summary": "Revoke sesi Bearer token di Redis", "responses": fiber.Map{"200": fiber.Map{"description": "Berhasil logout"}}}},
			"/api/v1/auth/moodle/users":       fiber.Map{"get": fiber.Map{"summary": "Daftar pengguna + kelas/cohort untuk Moodle LMS/CBT (Bearer MOODLE_SYNC_TOKEN)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}, "401": fiber.Map{"description": "Unauthorized"}}}},
			"/api/v1/auth/moodle/users/{identifier}": fiber.Map{"get": fiber.Map{"summary": "Profil pengguna + kelas/cohort untuk Moodle LMS/CBT (Bearer MOODLE_SYNC_TOKEN)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}, "404": fiber.Map{"description": "Not Found"}}}},
			"/api/v1/admin/users":             fiber.Map{"get": fiber.Map{"summary": "Daftar user berpaginasi", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/admin/roles":             fiber.Map{"get": fiber.Map{"summary": "Daftar 14 role sekolah", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/admin/user-roles":        fiber.Map{"post": fiber.Map{"summary": "Assign multi-role & scopeClassId", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/admin/parent-links":      fiber.Map{"get": fiber.Map{"summary": "Daftar relasi ortu-anak", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Buat relasi ortu-anak", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/admin/audit-logs":        fiber.Map{"get": fiber.Map{"summary": "Daftar audit log berpaginasi", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/admin/dlq":               fiber.Map{"get": fiber.Map{"summary": "Monitoring panjang antrean Redis & DLQ", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/admin/dlq/retry":         fiber.Map{"post": fiber.Map{"summary": "Retry manual item dari DLQ ke antrean aktif", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/executive/kpi":           fiber.Map{"get": fiber.Map{"summary": "KPI Kepala Sekolah", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/executive/approvals":     fiber.Map{"get": fiber.Map{"summary": "Daftar approval pimpinan", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/executive/ews":           fiber.Map{"get": fiber.Map{"summary": "Early Warning System", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/executive/supervisions":  fiber.Map{"get": fiber.Map{"summary": "Daftar supervisi/PKKS", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Jadwalkan supervisi/PKKS", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/curriculum/schedules":    fiber.Map{"get": fiber.Map{"summary": "Daftar jadwal", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Buat jadwal anti-bentrok", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}, "409": fiber.Map{"description": "Bentrok"}}}},
			"/api/v1/curriculum/teaching-documents": fiber.Map{"get": fiber.Map{"summary": "Daftar perangkat ajar", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/curriculum/report-cards/progress": fiber.Map{"get": fiber.Map{"summary": "Progres e-Rapor", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/student-affairs/attendances/summary": fiber.Map{"get": fiber.Map{"summary": "Ringkasan presensi", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/student-affairs/discipline-points":   fiber.Map{"get": fiber.Map{"summary": "Poin kedisiplinan", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Catat poin", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/student-affairs/extracurriculars":    fiber.Map{"get": fiber.Map{"summary": "Daftar ekskul", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Tambah ekskul", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/student-affairs/leave-requests/{id}": fiber.Map{"patch": fiber.Map{"summary": "Validasi/approval izin siswa oleh Kesiswaan", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/student-affairs/achievements":        fiber.Map{"get": fiber.Map{"summary": "Daftar prestasi siswa", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Catat prestasi siswa", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/student-affairs/ppdb-mpls":           fiber.Map{"get": fiber.Map{"summary": "Daftar peserta PPDB/MPLS", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Tambah peserta PPDB/MPLS", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/student-affairs/counseling-referrals": fiber.Map{"get": fiber.Map{"summary": "Daftar rujukan Kesiswaan ke BK", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Buat rujukan siswa ke BK", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/counseling/logs":         fiber.Map{"get": fiber.Map{"summary": "Log BK (RBAC ketat)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}, "403": fiber.Map{"description": "Forbidden"}}}, "post": fiber.Map{"summary": "Buat log BK", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/counseling/at-risk":      fiber.Map{"get": fiber.Map{"summary": "Rujukan siswa at-risk", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/teacher/schedules/today": fiber.Map{"get": fiber.Map{"summary": "Jadwal guru hari ini", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/teacher/journals":        fiber.Map{"get": fiber.Map{"summary": "Jurnal mengajar", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Buat jurnal", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/teacher/teaching-documents": fiber.Map{"post": fiber.Map{"summary": "Submit perangkat ajar guru", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/teacher/attendances":     fiber.Map{"post": fiber.Map{"summary": "Input presensi mapel", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/homeroom/students":       fiber.Map{"get": fiber.Map{"summary": "Daftar siswa rombel", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/homeroom/leave-requests": fiber.Map{"get": fiber.Map{"summary": "Daftar izin rombel", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/student/overview":        fiber.Map{"get": fiber.Map{"summary": "Overview siswa", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/student/report-cards":    fiber.Map{"get": fiber.Map{"summary": "Daftar e-Rapor siswa", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/parent/children":         fiber.Map{"get": fiber.Map{"summary": "Daftar anak terverifikasi", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/parent/leave-requests":   fiber.Map{"post": fiber.Map{"summary": "Ajukan izin anak", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/moodle-bridge/courses":   fiber.Map{"get": fiber.Map{"summary": "Kursus Moodle (Redis SWR)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/moodle-bridge/assignments": fiber.Map{"get": fiber.Map{"summary": "Tugas Moodle (Redis SWR)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/curriculum/exam-grades/import":      fiber.Map{"post": fiber.Map{"summary": "Bulk import nilai ujian (PTS/UTS/PAS/PAT/UAS)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/curriculum/exam-grades/sync-moodle": fiber.Map{"post": fiber.Map{"summary": "Tarik nilai mentah langsung dari Moodle ke exam_grades", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/reports/attendance/monthly":    fiber.Map{"get": fiber.Map{"summary": "Laporan presensi bulanan (JSON/CSV)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/reports/attendance/semester":   fiber.Map{"get": fiber.Map{"summary": "Laporan presensi semester (JSON/CSV)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/reports/grades":                fiber.Map{"get": fiber.Map{"summary": "Laporan nilai ujian tengah semester & semester (JSON/CSV)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/administration/students/bulk":  fiber.Map{"post": fiber.Map{"summary": "Bulk import data siswa (maks 1000)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/administration/students/export": fiber.Map{"get": fiber.Map{"summary": "Export CSV data siswa", "responses": fiber.Map{"200": fiber.Map{"description": "text/csv"}}}},
			"/api/v1/administration/staff/bulk":     fiber.Map{"post": fiber.Map{"summary": "Bulk import data GTK (maks 1000)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/administration/staff/export":   fiber.Map{"get": fiber.Map{"summary": "Export CSV data GTK", "responses": fiber.Map{"200": fiber.Map{"description": "text/csv"}}}},
			"/api/v1/library/books/bulk":            fiber.Map{"post": fiber.Map{"summary": "Bulk import katalog buku (maks 1000)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/library/books/export":          fiber.Map{"get": fiber.Map{"summary": "Export CSV katalog buku", "responses": fiber.Map{"200": fiber.Map{"description": "text/csv"}}}},
			"/api/v1/moodle-bridge/grades":          fiber.Map{"get": fiber.Map{"summary": "Nilai Moodle (Redis SWR)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/public/home":             fiber.Map{"get": fiber.Map{"summary": "Beranda publik CMS", "responses": fiber.Map{"200": fiber.Map{"description": "PublicHome", "content": fiber.Map{"application/json": fiber.Map{"schema": fiber.Map{"$ref": "#/components/schemas/PublicHome"}}}}}}},
			"/api/v1/public/articles":         fiber.Map{"get": fiber.Map{"summary": "Daftar berita publik", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/public/announcements":    fiber.Map{"get": fiber.Map{"summary": "Pengumuman publik", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/public/ppdb":             fiber.Map{"get": fiber.Map{"summary": "Informasi PPDB", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/public/feedback":         fiber.Map{"post": fiber.Map{"summary": "Kirim pengaduan publik", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/public/letters/verify/{qrToken}": fiber.Map{"get": fiber.Map{"summary": "Verifikasi QR E-Persuratan", "responses": fiber.Map{"200": fiber.Map{"description": "Valid"}, "404": fiber.Map{"description": "Tidak valid"}}}},
			"/api/v1/cms/articles":            fiber.Map{"post": fiber.Map{"summary": "Buat artikel CMS", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/cms/hero-banners":        fiber.Map{"post": fiber.Map{"summary": "Buat hero banner CMS", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/cms/announcements":       fiber.Map{"post": fiber.Map{"summary": "Buat pengumuman CMS", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/cms/alumni":              fiber.Map{"get": fiber.Map{"summary": "Daftar alumni", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Tambah alumni", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/cms/feedbacks":           fiber.Map{"get": fiber.Map{"summary": "Moderasi pengaduan publik", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/administration/students": fiber.Map{"get": fiber.Map{"summary": "Data induk siswa (SIS)", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/administration/staff":    fiber.Map{"get": fiber.Map{"summary": "Data GTK", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/administration/letters":  fiber.Map{"get": fiber.Map{"summary": "Daftar surat", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Buat surat otomatis QR", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/facilities/assets":       fiber.Map{"get": fiber.Map{"summary": "Inventaris aset & lab", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}},
			"/api/v1/facilities/tickets":      fiber.Map{"get": fiber.Map{"summary": "Daftar tiket kerusakan", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Buat tiket kerusakan", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/facilities/bookings":     fiber.Map{"get": fiber.Map{"summary": "Daftar booking ruang", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Booking ruang", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/facilities/lab-logs":     fiber.Map{"get": fiber.Map{"summary": "Daftar log penggunaan lab", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Catat log penggunaan lab", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/library/books":           fiber.Map{"get": fiber.Map{"summary": "Katalog buku", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Tambah buku", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/library/loans":           fiber.Map{"get": fiber.Map{"summary": "Daftar peminjaman", "responses": fiber.Map{"200": fiber.Map{"description": "OK"}}}, "post": fiber.Map{"summary": "Pinjam buku", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/files/upload":            fiber.Map{"post": fiber.Map{"summary": "Upload dokumen privat ke R2", "responses": fiber.Map{"201": fiber.Map{"description": "Created"}}}},
			"/api/v1/files/{id}":              fiber.Map{"get": fiber.Map{"summary": "Streaming dokumen privat dari R2", "responses": fiber.Map{"200": fiber.Map{"description": "Binary stream"}}}},
			"/api/v1/monitor":                 fiber.Map{"get": fiber.Map{"summary": "Live Traffic Monitor upstream Moodle", "responses": fiber.Map{"200": fiber.Map{"description": "TrafficMonitor", "content": fiber.Map{"application/json": fiber.Map{"schema": fiber.Map{"$ref": "#/components/schemas/TrafficMonitor"}}}}}}},
			"/api/v1/attendance/scan":         fiber.Map{"post": fiber.Map{"summary": "Producer burst scan presensi pagi", "responses": fiber.Map{"202": fiber.Map{"description": "Accepted"}}}},
		},
		"components": fiber.Map{
			"securitySchemes": fiber.Map{
				"bearerAuth": fiber.Map{"type": "http", "scheme": "bearer", "bearerFormat": "JWT"},
			},
			"schemas": fiber.Map{
				"AuthUser": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"username":     fiber.Map{"type": "string"},
						"fullName":     fiber.Map{"type": "string"},
						"email":        fiber.Map{"type": "string"},
						"roles":        fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}},
						"permissions":  fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}},
						"scopeClassId": fiber.Map{"type": "string", "nullable": true},
					},
					"required": []string{"id", "username", "fullName", "email", "roles", "permissions"},
				},
				"TrafficMonitor": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"totalRequests":      fiber.Map{"type": "integer"},
						"activeWorkers":      fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}},
						"activeWorkerCount":  fiber.Map{"type": "integer"},
						"avgLatencyMs":       fiber.Map{"type": "number"},
						"error5xxPercent":    fiber.Map{"type": "number"},
						"workerDistribution": fiber.Map{"type": "object", "additionalProperties": fiber.Map{"type": "integer"}},
						"recentLogs":         fiber.Map{"type": "array", "items": fiber.Map{"type": "object"}},
					},
				},
				"PublicHome": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"banners":       fiber.Map{"type": "array", "items": fiber.Map{"type": "object"}},
						"stats":         fiber.Map{"type": "object"},
						"latestNews":    fiber.Map{"type": "array", "items": fiber.Map{"type": "object"}},
						"announcements": fiber.Map{"type": "array", "items": fiber.Map{"type": "object"}},
					},
				},
				"PaginationMeta": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"page":  fiber.Map{"type": "integer"},
						"limit": fiber.Map{"type": "integer"},
						"total": fiber.Map{"type": "integer"},
					},
					"required": []string{"page", "limit", "total"},
				},
				"ApiError": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"success": fiber.Map{"type": "boolean", "example": false},
						"error": fiber.Map{
							"type": "object",
							"properties": fiber.Map{
								"code":    fiber.Map{"type": "string"},
								"message": fiber.Map{"type": "string"},
							},
							"required": []string{"code", "message"},
						},
					},
					"required": []string{"success", "error"},
				},
			},
		},
	}
	// Kelompokkan setiap operasi ke dalam block/tag Swagger UI secara otomatis
	// agar endpoint tidak bercampur di bawah "default".
	if paths, ok := spec["paths"].(fiber.Map); ok {
		for path, methodsRaw := range paths {
			tag := resolveSwaggerTag(path)
			methods, ok := methodsRaw.(fiber.Map)
			if !ok {
				continue
			}
			for _, opRaw := range methods {
				if op, ok := opRaw.(fiber.Map); ok {
					op["tags"] = []string{tag}
				}
			}
		}
	}

	spec["tags"] = []fiber.Map{
		{"name": "System", "description": "Healthcheck gateway, downstream, dan metrik Prometheus"},
		{"name": "Auth", "description": "Autentikasi OIDC SSO, JWT Bearer, dan sinkronisasi user Moodle"},
		{"name": "Admin", "description": "Manajemen user, role RBAC, relasi orang tua-anak, dan audit log"},
		{"name": "Executive", "description": "Dashboard Kepala Sekolah, approval center, EWS, dan supervisi/PKKS"},
		{"name": "Curriculum", "description": "Jadwal anti-bentrok, perangkat ajar, e-Rapor, dan nilai ujian"},
		{"name": "Student Affairs", "description": "Presensi, poin kedisiplinan, ekskul, prestasi, PPDB/MPLS, dan rujukan BK"},
		{"name": "Counseling (BK)", "description": "Log konseling BK terisolasi RBAC ketat dan daftar siswa at-risk"},
		{"name": "Teacher", "description": "Jadwal harian guru, jurnal mengajar, perangkat ajar, dan presensi mapel"},
		{"name": "Homeroom", "description": "Daftar siswa dan validasi izin rombel Wali Kelas"},
		{"name": "Student", "description": "Overview dan e-Rapor pribadi siswa"},
		{"name": "Parent", "description": "Profil anak tertaut dan pengajuan izin online orang tua"},
		{"name": "Reports", "description": "Laporan presensi bulanan/semester dan laporan nilai ujian (JSON/CSV)"},
		{"name": "Moodle Bridge", "description": "Proxy kursus, tugas, dan nilai Moodle (Redis stale-while-revalidate)"},
		{"name": "Public", "description": "Portal publik CMS, verifikasi QR surat, dan pengaduan publik"},
		{"name": "CMS / Humas", "description": "Pengelolaan artikel, banner, pengumuman, alumni, dan moderasi feedback"},
		{"name": "Administration (TU)", "description": "Data induk SIS, GTK, E-Persuratan, serta bulk import/export CSV"},
		{"name": "Facilities (Sarpras)", "description": "Inventaris aset, tiket kerusakan, booking ruang, dan log lab"},
		{"name": "Library & Lab", "description": "Katalog buku, sirkulasi peminjaman, dan bulk import/export CSV"},
		{"name": "Files (R2)", "description": "Upload dan streaming dokumen privat Cloudflare R2"},
		{"name": "Worker & Monitor", "description": "Live traffic monitor Moodle, burst scan presensi, dan manajemen DLQ"},
	}

	return c.JSON(spec)
}

func resolveSwaggerTag(path string) string {
	switch {
	case path == "/health" || path == "/metrics":
		return "System"
	case strings.HasPrefix(path, "/api/v1/admin/dlq"), path == "/api/v1/monitor", path == "/api/v1/attendance/scan":
		return "Worker & Monitor"
	case strings.HasPrefix(path, "/api/v1/auth/"):
		return "Auth"
	case strings.HasPrefix(path, "/api/v1/admin/"):
		return "Admin"
	case strings.HasPrefix(path, "/api/v1/executive/"):
		return "Executive"
	case strings.HasPrefix(path, "/api/v1/curriculum/"):
		return "Curriculum"
	case strings.HasPrefix(path, "/api/v1/student-affairs/"):
		return "Student Affairs"
	case strings.HasPrefix(path, "/api/v1/counseling/"):
		return "Counseling (BK)"
	case strings.HasPrefix(path, "/api/v1/teacher/"):
		return "Teacher"
	case strings.HasPrefix(path, "/api/v1/homeroom/"):
		return "Homeroom"
	case strings.HasPrefix(path, "/api/v1/student/"):
		return "Student"
	case strings.HasPrefix(path, "/api/v1/parent/"):
		return "Parent"
	case strings.HasPrefix(path, "/api/v1/reports/"):
		return "Reports"
	case strings.HasPrefix(path, "/api/v1/moodle-bridge/"):
		return "Moodle Bridge"
	case strings.HasPrefix(path, "/api/v1/public/"):
		return "Public"
	case strings.HasPrefix(path, "/api/v1/cms/"):
		return "CMS / Humas"
	case strings.HasPrefix(path, "/api/v1/administration/"):
		return "Administration (TU)"
	case strings.HasPrefix(path, "/api/v1/facilities/"):
		return "Facilities (Sarpras)"
	case strings.HasPrefix(path, "/api/v1/library/"):
		return "Library & Lab"
	case strings.HasPrefix(path, "/api/v1/files/"):
		return "Files (R2)"
	default:
		return "System"
	}
}
