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
			"description": "Agregasi kontrak OpenAPI 100% endpoint seluruh microservice smpn29-portal-api (auth, academic, ops, worker) untuk smpn29-portal-web.",
		},
		"servers": []fiber.Map{
			{"url": "https://api.smpn29jkt.sch.id", "description": "Production API Gateway"},
		},
		"paths": fiber.Map{
			// System
			"/health":  fiber.Map{"get": op("Healthcheck gateway & downstream", "200", "Sehat")},
			"/metrics": fiber.Map{"get": op("Prometheus metrics", "200", "text/plain")},

			// Auth
			"/api/v1/auth/login":                   fiber.Map{"get": op("Redirect login SSO OIDC", "302", "Redirect ke Keycloak")},
			"/api/v1/auth/callback":                fiber.Map{"get": op("Callback OIDC & terbitkan Bearer JWT", "200", "{ accessToken, tokenType, expiresIn, user }")},
			"/api/v1/auth/me":                      fiber.Map{"get": opWithSchema("Profil AuthUser aktif", "200", "AuthUser", "#/components/schemas/AuthUser")},
			"/api/v1/auth/logout":                  fiber.Map{"post": op("Revoke sesi Bearer token di Redis", "200", "Berhasil logout")},
			"/api/v1/auth/moodle/users":            fiber.Map{"get": op("Daftar user + kelas/cohort untuk Moodle LMS/CBT (Bearer MOODLE_SYNC_TOKEN)", "200", "OK")},
			"/api/v1/auth/moodle/users/{identifier}": fiber.Map{"get": op("Detail user + kelas/cohort untuk Moodle LMS/CBT (Bearer MOODLE_SYNC_TOKEN)", "200", "OK")},

			// Admin
			"/api/v1/admin/users":            fiber.Map{"get": op("Daftar user berpaginasi", "200", "OK")},
			"/api/v1/admin/users/{id}":       fiber.Map{"get": op("Detail user beserta multi-role", "200", "OK")},
			"/api/v1/admin/users/{id}/status": fiber.Map{"patch": op("Aktifkan/nonaktifkan akun user", "200", "OK")},
			"/api/v1/admin/roles":            fiber.Map{"get": op("Daftar 14 role resmi sekolah", "200", "OK")},
			"/api/v1/admin/user-roles":       fiber.Map{"post": op("Assign multi-role & scopeClassId", "201", "Created")},
			"/api/v1/admin/user-roles/{id}":  fiber.Map{"delete": op("Cabut assignment role user", "200", "Deleted")},
			"/api/v1/admin/parent-links":     fiber.Map{"get": op("Daftar relasi orang tua-anak", "200", "OK"), "post": op("Buat relasi orang tua-anak", "201", "Created")},
			"/api/v1/admin/parent-links/{id}": fiber.Map{"delete": op("Hapus relasi orang tua-anak", "200", "Deleted")},
			"/api/v1/admin/audit-logs":       fiber.Map{"get": op("Daftar audit log keamanan berpaginasi", "200", "OK")},

			// Executive (Kepala Sekolah)
			"/api/v1/executive/kpi":               fiber.Map{"get": op("KPI ringkas Kepala Sekolah", "200", "OK")},
			"/api/v1/executive/approvals":         fiber.Map{"get": op("Daftar antrean approval pimpinan", "200", "OK")},
			"/api/v1/executive/approvals/{id}":    fiber.Map{"patch": op("Setujui atau tolak approval", "200", "OK")},
			"/api/v1/executive/ews":               fiber.Map{"get": op("Early Warning System siswa kritis", "200", "OK")},
			"/api/v1/executive/supervisions":      fiber.Map{"get": op("Daftar supervisi/PKKS", "200", "OK"), "post": op("Jadwalkan supervisi/PKKS", "201", "Created")},
			"/api/v1/executive/supervisions/{id}": fiber.Map{"patch": op("Update hasil/status supervisi/PKKS", "200", "OK")},

			// Curriculum (Wakasek Kurikulum)
			"/api/v1/curriculum/schedules":                    fiber.Map{"get": op("Daftar jadwal pelajaran", "200", "OK"), "post": op("Buat jadwal anti-bentrok", "201", "Created")},
			"/api/v1/curriculum/schedules/{id}":               fiber.Map{"patch": op("Edit jadwal pelajaran anti-bentrok", "200", "OK"), "delete": op("Hapus jadwal pelajaran", "200", "Deleted")},
			"/api/v1/curriculum/teaching-documents":           fiber.Map{"get": op("Daftar perangkat ajar guru", "200", "OK")},
			"/api/v1/curriculum/teaching-documents/{id}/verify": fiber.Map{"patch": op("Verifikasi perangkat ajar guru", "200", "OK")},
			"/api/v1/curriculum/report-cards/progress":        fiber.Map{"get": op("Progres pengisian e-Rapor", "200", "OK")},
			"/api/v1/curriculum/exam-grades/import":           fiber.Map{"post": op("Bulk import nilai ujian (PTS/UTS/PAS/PAT/UAS)", "200", "OK")},
			"/api/v1/curriculum/exam-grades/sync-moodle":      fiber.Map{"post": op("Tarik nilai mentah dari Moodle ke exam_grades", "200", "OK")},

			// Student Affairs (Wakasek Kesiswaan)
			"/api/v1/student-affairs/attendances":                          fiber.Map{"post": op("Catat/update presensi harian siswa", "200", "OK")},
			"/api/v1/student-affairs/attendances/summary":                  fiber.Map{"get": op("Ringkasan presensi siswa", "200", "OK")},
			"/api/v1/student-affairs/leave-requests":                       fiber.Map{"get": op("Daftar pengajuan izin siswa", "200", "OK")},
			"/api/v1/student-affairs/leave-requests/{id}":                  fiber.Map{"patch": op("Validasi/approval izin siswa oleh Kesiswaan", "200", "OK")},
			"/api/v1/student-affairs/discipline-points":                    fiber.Map{"get": op("Daftar poin kedisiplinan", "200", "OK"), "post": op("Catat poin kedisiplinan", "201", "Created")},
			"/api/v1/student-affairs/discipline-points/{id}":               fiber.Map{"patch": op("Edit poin kedisiplinan", "200", "OK"), "delete": op("Hapus poin kedisiplinan", "200", "Deleted")},
			"/api/v1/student-affairs/extracurriculars":                     fiber.Map{"get": op("Daftar ekstrakurikuler", "200", "OK"), "post": op("Tambah ekstrakurikuler", "201", "Created")},
			"/api/v1/student-affairs/extracurriculars/{id}":                fiber.Map{"patch": op("Edit ekstrakurikuler", "200", "OK"), "delete": op("Hapus ekstrakurikuler", "200", "Deleted")},
			"/api/v1/student-affairs/extracurriculars/{id}/members":        fiber.Map{"get": op("Daftar anggota ekstrakurikuler", "200", "OK"), "post": op("Tambah anggota ekstrakurikuler", "201", "Created")},
			"/api/v1/student-affairs/extracurriculars/{id}/members/{studentId}": fiber.Map{"delete": op("Keluarkan anggota ekstrakurikuler", "200", "Deleted")},
			"/api/v1/student-affairs/achievements":                         fiber.Map{"get": op("Daftar prestasi siswa", "200", "OK"), "post": op("Catat prestasi siswa", "201", "Created")},
			"/api/v1/student-affairs/achievements/{id}":                    fiber.Map{"patch": op("Edit prestasi siswa", "200", "OK"), "delete": op("Hapus prestasi siswa", "200", "Deleted")},
			"/api/v1/student-affairs/ppdb-mpls":                            fiber.Map{"get": op("Daftar peserta PPDB/MPLS", "200", "OK"), "post": op("Tambah peserta PPDB/MPLS", "201", "Created")},
			"/api/v1/student-affairs/ppdb-mpls/{id}/status":                fiber.Map{"patch": op("Update status peserta PPDB/MPLS", "200", "OK")},
			"/api/v1/student-affairs/counseling-referrals":                 fiber.Map{"get": op("Daftar rujukan Kesiswaan ke BK", "200", "OK"), "post": op("Buat rujukan siswa ke BK", "201", "Created")},

			// Counseling (BK - RBAC Ketat)
			"/api/v1/counseling/logs":                  fiber.Map{"get": op("Daftar log BK (RBAC ketat)", "200", "OK"), "post": op("Buat log konseling BK", "201", "Created")},
			"/api/v1/counseling/logs/{id}":             fiber.Map{"patch": op("Edit log konseling BK", "200", "OK"), "delete": op("Hapus log konseling BK", "200", "Deleted")},
			"/api/v1/counseling/at-risk":               fiber.Map{"get": op("Daftar rujukan siswa at-risk", "200", "OK")},
			"/api/v1/counseling/referrals/{id}/status": fiber.Map{"patch": op("Update status rujukan BK (OPEN/ACCEPTED/CLOSED)", "200", "OK")},

			// Teacher (Guru)
			"/api/v1/teacher/schedules/today":    fiber.Map{"get": op("Jadwal mengajar guru hari ini", "200", "OK")},
			"/api/v1/teacher/journals":           fiber.Map{"get": op("Daftar jurnal mengajar guru", "200", "OK"), "post": op("Buat jurnal mengajar", "201", "Created")},
			"/api/v1/teacher/journals/{id}":      fiber.Map{"patch": op("Edit jurnal mengajar", "200", "OK"), "delete": op("Hapus jurnal mengajar", "200", "Deleted")},
			"/api/v1/teacher/teaching-documents": fiber.Map{"post": op("Submit perangkat ajar guru", "201", "Created")},
			"/api/v1/teacher/attendances":        fiber.Map{"post": op("Input presensi mapel oleh guru", "200", "OK")},

			// Homeroom (Wali Kelas - Scoped)
			"/api/v1/homeroom/students":            fiber.Map{"get": op("Daftar siswa rombel sesuai scopeClassId", "200", "OK")},
			"/api/v1/homeroom/leave-requests":      fiber.Map{"get": op("Daftar pengajuan izin siswa rombel", "200", "OK")},
			"/api/v1/homeroom/leave-requests/{id}": fiber.Map{"patch": op("Review/setujui/tolak izin siswa rombel", "200", "OK")},

			// Student (Siswa)
			"/api/v1/student/overview":     fiber.Map{"get": op("Overview harian siswa (jadwal, presensi, poin)", "200", "OK")},
			"/api/v1/student/report-cards": fiber.Map{"get": op("Daftar e-Rapor pribadi siswa", "200", "OK")},

			// Parent (Orang Tua)
			"/api/v1/parent/children":                    fiber.Map{"get": op("Daftar anak terverifikasi (parent_student_links)", "200", "OK")},
			"/api/v1/parent/children/{studentId}/overview": fiber.Map{"get": op("Overview nilai, presensi & poin anak", "200", "OK")},
			"/api/v1/parent/leave-requests":              fiber.Map{"post": op("Ajukan izin online untuk anak", "201", "Created")},

			// Reports
			"/api/v1/reports/attendance/monthly":  fiber.Map{"get": op("Laporan presensi bulanan (JSON/CSV)", "200", "OK")},
			"/api/v1/reports/attendance/semester": fiber.Map{"get": op("Laporan presensi semester (JSON/CSV)", "200", "OK")},
			"/api/v1/reports/grades":              fiber.Map{"get": op("Laporan nilai ujian PTS/UTS/PAS/PAT/UAS (JSON/CSV)", "200", "OK")},

			// Moodle Bridge (Redis SWR)
			"/api/v1/moodle-bridge/courses":     fiber.Map{"get": op("Daftar kursus Moodle (Redis SWR)", "200", "OK")},
			"/api/v1/moodle-bridge/assignments": fiber.Map{"get": op("Daftar tugas Moodle (Redis SWR)", "200", "OK")},
			"/api/v1/moodle-bridge/grades":      fiber.Map{"get": op("Ringkasan nilai Moodle (Redis SWR)", "200", "OK")},
			"/api/v1/moodle-bridge/summary":     fiber.Map{"get": op("Ringkasan gabungan LMS/CBT Moodle (Redis SWR)", "200", "OK")},

			// Public (Tanpa Auth)
			"/api/v1/public/home":                    fiber.Map{"get": opWithSchema("Beranda publik CMS (Redis cache)", "200", "PublicHome", "#/components/schemas/PublicHome")},
			"/api/v1/public/articles":                fiber.Map{"get": op("Daftar artikel berita publik", "200", "OK")},
			"/api/v1/public/articles/{slug}":         fiber.Map{"get": op("Detail artikel berita publik", "200", "OK")},
			"/api/v1/public/announcements":           fiber.Map{"get": op("Daftar pengumuman publik", "200", "OK")},
			"/api/v1/public/ppdb":                    fiber.Map{"get": op("Informasi publik PPDB", "200", "OK")},
			"/api/v1/public/feedback":                fiber.Map{"post": op("Kirim pengaduan publik (rate limited)", "201", "Created")},
			"/api/v1/public/letters/verify/{qrToken}": fiber.Map{"get": op("Verifikasi keaslian E-Persuratan via token QR", "200", "Valid")},

			// CMS / Humas
			"/api/v1/cms/articles":            fiber.Map{"post": op("Buat artikel CMS", "201", "Created")},
			"/api/v1/cms/articles/{id}":       fiber.Map{"patch": op("Edit artikel CMS", "200", "OK"), "delete": op("Hapus artikel CMS", "200", "Deleted")},
			"/api/v1/cms/hero-banners":        fiber.Map{"post": op("Buat hero banner CMS", "201", "Created")},
			"/api/v1/cms/hero-banners/{id}":   fiber.Map{"patch": op("Edit hero banner CMS", "200", "OK"), "delete": op("Hapus hero banner CMS", "200", "Deleted")},
			"/api/v1/cms/announcements":       fiber.Map{"post": op("Buat pengumuman CMS", "201", "Created")},
			"/api/v1/cms/announcements/{id}":  fiber.Map{"patch": op("Edit pengumuman CMS", "200", "OK"), "delete": op("Hapus pengumuman CMS", "200", "Deleted")},
			"/api/v1/cms/alumni":              fiber.Map{"get": op("Daftar alumni", "200", "OK"), "post": op("Tambah data alumni", "201", "Created")},
			"/api/v1/cms/feedbacks":           fiber.Map{"get": op("Daftar pengaduan publik untuk moderasi", "200", "OK")},
			"/api/v1/cms/feedbacks/{id}/status": fiber.Map{"patch": op("Update status moderasi pengaduan publik", "200", "OK")},

			// Administration (TU)
			"/api/v1/administration/students":        fiber.Map{"get": op("Daftar data induk siswa (SIS)", "200", "OK")},
			"/api/v1/administration/students/{id}":   fiber.Map{"patch": op("Edit data induk siswa", "200", "OK"), "delete": op("Hapus data induk siswa", "200", "Deleted")},
			"/api/v1/administration/students/bulk":   fiber.Map{"post": op("Bulk import data siswa (maks 1000)", "200", "OK")},
			"/api/v1/administration/students/export": fiber.Map{"get": op("Export CSV data siswa", "200", "text/csv")},
			"/api/v1/administration/staff":           fiber.Map{"get": op("Daftar data GTK", "200", "OK")},
			"/api/v1/administration/staff/{id}":      fiber.Map{"patch": op("Edit data GTK", "200", "OK"), "delete": op("Hapus data GTK", "200", "Deleted")},
			"/api/v1/administration/staff/bulk":      fiber.Map{"post": op("Bulk import data GTK (maks 1000)", "200", "OK")},
			"/api/v1/administration/staff/export":    fiber.Map{"get": op("Export CSV data GTK", "200", "text/csv")},
			"/api/v1/administration/letters":         fiber.Map{"get": op("Daftar E-Persuratan", "200", "OK"), "post": op("Buat surat otomatis dengan token QR", "201", "Created")},
			"/api/v1/administration/letters/{id}/status": fiber.Map{"patch": op("Update status surat (ISSUE/REVOKE)", "200", "OK")},
			"/api/v1/administration/letters/{id}":    fiber.Map{"delete": op("Hapus surat", "200", "Deleted")},

			// Facilities (Sarpras & Lab)
			"/api/v1/facilities/assets":        fiber.Map{"get": op("Daftar inventaris aset & lab CBT", "200", "OK"), "post": op("Tambah aset", "201", "Created")},
			"/api/v1/facilities/assets/{id}":   fiber.Map{"patch": op("Edit data aset", "200", "OK"), "delete": op("Hapus aset", "200", "Deleted")},
			"/api/v1/facilities/tickets":       fiber.Map{"get": op("Daftar tiket kerusakan sarpras", "200", "OK"), "post": op("Buat tiket kerusakan", "201", "Created")},
			"/api/v1/facilities/tickets/{id}":  fiber.Map{"patch": op("Update status tiket kerusakan", "200", "OK")},
			"/api/v1/facilities/bookings":      fiber.Map{"get": op("Daftar booking ruang", "200", "OK"), "post": op("Ajukan booking ruang", "201", "Created")},
			"/api/v1/facilities/bookings/{id}": fiber.Map{"patch": op("Approve/reject booking ruang", "200", "OK")},
			"/api/v1/facilities/lab-logs":      fiber.Map{"get": op("Daftar log penggunaan laboratorium", "200", "OK"), "post": op("Catat log penggunaan laboratorium", "201", "Created")},

			// Library & Lab
			"/api/v1/library/books":           fiber.Map{"get": op("Daftar katalog buku", "200", "OK"), "post": op("Tambah buku", "201", "Created")},
			"/api/v1/library/books/{id}":      fiber.Map{"patch": op("Edit data buku", "200", "OK"), "delete": op("Hapus buku", "200", "Deleted")},
			"/api/v1/library/books/bulk":      fiber.Map{"post": op("Bulk import katalog buku (maks 1000)", "200", "OK")},
			"/api/v1/library/books/export":    fiber.Map{"get": op("Export CSV katalog buku", "200", "text/csv")},
			"/api/v1/library/loans":           fiber.Map{"get": op("Daftar sirkulasi peminjaman buku", "200", "OK"), "post": op("Catat peminjaman buku", "201", "Created")},
			"/api/v1/library/loans/{id}/return": fiber.Map{"patch": op("Catat pengembalian buku & hitung denda", "200", "OK")},

			// Files (Cloudflare R2 Private Streaming)
			"/api/v1/files/upload": fiber.Map{"post": op("Upload dokumen privat ke R2 (magic-byte sniff)", "201", "Created")},
			"/api/v1/files/{id}":   fiber.Map{"get": op("Streaming dokumen privat dari R2 (no-store)", "200", "Binary stream")},

			// Worker & Monitor
			"/api/v1/monitor":         fiber.Map{"get": opWithSchema("Live Traffic Monitor upstream Moodle", "200", "TrafficMonitor", "#/components/schemas/TrafficMonitor")},
			"/api/v1/attendance/scan": fiber.Map{"post": op("Producer burst scan presensi pagi (Redis queue)", "202", "Accepted")},
			"/api/v1/admin/dlq":       fiber.Map{"get": op("Monitoring panjang antrean Redis & DLQ", "200", "OK")},
			"/api/v1/admin/dlq/retry": fiber.Map{"post": op("Retry manual item dari DLQ ke antrean aktif", "200", "OK")},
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

	// Tambahkan tags, path parameters, dan security bearerAuth secara otomatis
	if paths, ok := spec["paths"].(fiber.Map); ok {
		for path, methodsRaw := range paths {
			tag := resolveSwaggerTag(path)
			params := extractPathParams(path)
			isPrivate := isPrivatePath(path)

			methods, ok := methodsRaw.(fiber.Map)
			if !ok {
				continue
			}
			for _, opRaw := range methods {
				operation, ok := opRaw.(fiber.Map)
				if !ok {
					continue
				}
				operation["tags"] = []string{tag}
				if len(params) > 0 {
					operation["parameters"] = params
				}
				if isPrivate {
					operation["security"] = []fiber.Map{{"bearerAuth": []string{}}}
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

func op(summary, code, desc string) fiber.Map {
	return fiber.Map{
		"summary":   summary,
		"responses": fiber.Map{code: fiber.Map{"description": desc}},
	}
}

func opWithSchema(summary, code, desc, ref string) fiber.Map {
	return fiber.Map{
		"summary": summary,
		"responses": fiber.Map{
			code: fiber.Map{
				"description": desc,
				"content": fiber.Map{
					"application/json": fiber.Map{
						"schema": fiber.Map{"$ref": ref},
					},
				},
			},
		},
	}
}

func isPrivatePath(path string) bool {
	if path == "/health" || path == "/metrics" || path == "/api/v1/auth/login" || path == "/api/v1/auth/callback" {
		return false
	}
	return !strings.HasPrefix(path, "/api/v1/public/")
}

func extractPathParams(path string) []fiber.Map {
	var params []fiber.Map
	for _, seg := range strings.Split(path, "/") {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			name := strings.TrimSuffix(strings.TrimPrefix(seg, "{"), "}")
			params = append(params, fiber.Map{
				"name":     name,
				"in":       "path",
				"required": true,
				"schema":   fiber.Map{"type": "string"},
			})
		}
	}
	return params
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
