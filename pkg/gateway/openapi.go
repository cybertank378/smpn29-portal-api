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
			{"url": "http://localhost:8080", "description": "Local Development Gateway"},
		},
		"paths": fiber.Map{
			// System
			"/health":  fiber.Map{"get": op("Healthcheck gateway & downstream", "200", "Sehat")},
			"/metrics": fiber.Map{
				"get": fiber.Map{
					"summary":     "Prometheus metrics",
					"description": "Metrik format Prometheus text/plain.",
					"responses": fiber.Map{
						"200": fiber.Map{
							"description": "Prometheus metrics (text/plain)",
							"content": fiber.Map{
								"text/plain": fiber.Map{"schema": fiber.Map{"type": "string"}},
							},
						},
					},
				},
			},

			// Auth
			"/api/v1/auth/login": fiber.Map{
				"get": fiber.Map{
					"summary":     "Redirect login SSO OIDC",
					"description": "Membuat state CSRF acak di Redis (TTL 5 menit) dan mengarahkan browser ke Identity Provider OIDC.",
					"responses": fiber.Map{
						"302": fiber.Map{"description": "Redirect ke Keycloak / IdP OIDC"},
						"500": errResp("Gagal memulai proses login SSO"),
					},
				},
			},
			"/api/v1/auth/callback": fiber.Map{
				"get": fiber.Map{
					"summary":     "Callback OIDC & terbitkan Bearer JWT",
					"description": "Memvalidasi state CSRF, menukar authorization code, melakukan upsert user, dan menerbitkan token Bearer JWT.",
					"parameters": []fiber.Map{
						queryParam("state", "string", "State CSRF dari proses /api/v1/auth/login", true),
						queryParam("code", "string", "Authorization code dari Identity Provider OIDC", true),
					},
					"responses": fiber.Map{
						"200": okResp("Login berhasil, accessToken Bearer JWT diterbitkan", envelopeSchema(refSchema("AuthCallbackData"), false)),
						"400": errResp("Parameter state/code tidak lengkap atau state CSRF tidak valid"),
						"401": errResp("Gagal memverifikasi login SSO"),
					},
				},
			},
			"/api/v1/auth/me": fiber.Map{
				"get": fiber.Map{
					"summary":     "Profil AuthUser aktif",
					"description": "Membutuhkan Authorization: Bearer <JWT> yang valid dan belum dicabut di Redis.",
					"responses": fiber.Map{
						"200": okResp("Profil pengguna aktif beserta roles & permissions", envelopeSchema(refSchema("AuthUser"), false)),
						"401": errResp("Token Bearer tidak ada, tidak valid, atau sudah dicabut"),
					},
				},
			},
			"/api/v1/auth/logout": fiber.Map{
				"post": fiber.Map{
					"summary":     "Revoke sesi Bearer token di Redis",
					"description": "Mencabut jti token Bearer JWT pada Redis dan mencatat event AUTH_LOGOUT ke audit_logs.",
					"responses": fiber.Map{
						"200": okResp("Berhasil keluar dari sesi", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"message": fiber.Map{"type": "string"}}}, false)),
						"500": errResp("Gagal mencabut sesi login"),
					},
				},
			},
			"/api/v1/auth/moodle/users": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar user + kelas/cohort untuk Moodle LMS/CBT",
					"description": "Endpoint integrasi machine-to-machine untuk Moodle LMS/CBT. Wajib Authorization: Bearer <MOODLE_SYNC_TOKEN>.",
					"security":    []fiber.Map{{"moodleSyncAuth": []string{}}},
					"parameters": append(paginationParams(),
						queryParam("classId", "string", "Filter berdasarkan ID kelas (opsional)", false),
						queryParam("role", "string", "Filter berdasarkan kode role portal (opsional)", false),
					),
					"responses": fiber.Map{
						"200": okResp("Daftar pengguna Moodle berpaginasi", envelopeSchema(arrayRefSchema("MoodleUserProfile"), true)),
						"401": errResp("Header Bearer token tidak ada atau MOODLE_SYNC_TOKEN tidak valid"),
						"503": errResp("MOODLE_SYNC_TOKEN belum dikonfigurasi"),
					},
				},
			},
			"/api/v1/auth/moodle/users/{identifier}": fiber.Map{
				"get": fiber.Map{
					"summary":     "Detail user + kelas/cohort untuk Moodle LMS/CBT",
					"description": "Mencari user berdasarkan username, email, atau sso_sub. Wajib Authorization: Bearer <MOODLE_SYNC_TOKEN>.",
					"security":    []fiber.Map{{"moodleSyncAuth": []string{}}},
					"responses": fiber.Map{
						"200": okResp("Profil pengguna & cohort untuk Moodle", envelopeSchema(refSchema("MoodleUserProfile"), false)),
						"400": errResp("Identifier tidak valid"),
						"401": errResp("Header Bearer token tidak ada atau MOODLE_SYNC_TOKEN tidak valid"),
						"404": errResp("Pengguna tidak ditemukan"),
						"503": errResp("MOODLE_SYNC_TOKEN belum dikonfigurasi"),
					},
				},
			},

			// Admin
			"/api/v1/admin/users": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar user berpaginasi",
					"description": "Memerlukan permission RBAC `admin.manage`.",
					"parameters":  append(paginationParams(), queryParam("search", "string", "Pencarian username/email/nama lengkap", false)),
					"responses": fiber.Map{
						"200": okResp("Daftar user berpaginasi", envelopeSchema(arrayRefSchema("User"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
					},
				},
			},
			"/api/v1/admin/users/{id}": fiber.Map{
				"get": fiber.Map{
					"summary":     "Detail user beserta multi-role",
					"description": "Memerlukan permission RBAC `admin.manage`.",
					"responses": fiber.Map{
						"200": okResp("Detail user beserta daftar assignments", envelopeSchema(refSchema("UserDetail"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
						"404": errResp("Pengguna tidak ditemukan"),
					},
				},
			},
			"/api/v1/admin/users/{id}/status": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Aktifkan/nonaktifkan akun user",
					"description": "Memerlukan permission RBAC `admin.manage`. Mutasi dicatat ke `audit_logs`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"isActive"},
						"properties": fiber.Map{
							"isActive": fiber.Map{"type": "boolean"},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Status user diperbarui", envelopeSchema(refSchema("User"), false)),
						"400": errResp("Field isActive wajib disertakan"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
					},
				},
			},
			"/api/v1/admin/permissions": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar seluruh permission dikelompokkan per module",
					"description": "Memerlukan permission RBAC `admin.manage`. Digunakan frontend untuk render checkbox matrix role.",
					"responses": fiber.Map{
						"200": okResp("Daftar permission per module", envelopeSchema(fiber.Map{"type": "object", "additionalProperties": arrayRefSchema("PermissionRecord")}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
					},
				},
			},
			"/api/v1/admin/roles": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar seluruh role beserta permissions & userCount",
					"description": "Memerlukan permission RBAC `admin.manage`.",
					"responses": fiber.Map{
						"200": okResp("Daftar role sekolah", envelopeSchema(arrayRefSchema("Role"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat role custom baru",
					"description": "Memerlukan permission RBAC `admin.manage`. Role custom dibuat dengan `isSystem = false`.",
					"requestBody": jsonBody(refSchema("CreateRoleInput")),
					"responses": fiber.Map{
						"201": okResp("Role dibuat", envelopeSchema(refSchema("Role"), false)),
						"400": errResp("Validasi gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
						"409": errResp("DUPLICATE_ROLE_CODE"),
					},
				},
			},
			"/api/v1/admin/roles/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Perbarui metadata role",
					"description": "Memerlukan permission RBAC `admin.manage`. Menonaktifkan role `ADMIN` ditolak `400`.",
					"requestBody": jsonBody(refSchema("UpdateRoleInput")),
					"responses": fiber.Map{
						"200": okResp("Role diperbarui", envelopeSchema(refSchema("Role"), false)),
						"400": errResp("CANNOT_DEACTIVATE_ADMIN atau validasi gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
						"404": errResp("Role tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus role custom",
					"description": "Memerlukan permission RBAC `admin.manage`. Ditolak `400 SYSTEM_ROLE_PROTECTED` jika `isSystem = true` atau `409 ROLE_IN_USE` jika masih dipakai user.",
					"responses": fiber.Map{
						"200": okResp("Role dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("SYSTEM_ROLE_PROTECTED"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
						"404": errResp("Role tidak ditemukan"),
						"409": errResp("ROLE_IN_USE"),
					},
				},
			},
			"/api/v1/admin/roles/{id}/permissions": fiber.Map{
				"put": fiber.Map{
					"summary":     "Perbarui matriks permission satu role secara atomik",
					"description": "Memerlukan permission RBAC `admin.manage`. Mencatat `ADMIN_UPDATE_ROLE_PERMISSIONS` ke `audit_logs` dan invalidasi cache Redis.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"permissionIds"},
						"properties": fiber.Map{
							"permissionIds": fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Permission role diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"roleId": fiber.Map{"type": "string"}, "permissions": fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
						"404": errResp("Role tidak ditemukan"),
					},
				},
			},
			"/api/v1/admin/user-roles": fiber.Map{
				"post": fiber.Map{
					"summary":     "Assign multi-role & scopeClassId",
					"description": "Memerlukan permission RBAC `admin.manage`. Mutasi dicatat ke `audit_logs`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"userId", "roleId"},
						"properties": fiber.Map{
							"userId":       fiber.Map{"type": "string"},
							"roleId":       fiber.Map{"type": "string"},
							"scopeClassId": fiber.Map{"type": "string", "nullable": true},
						},
					}),
					"responses": fiber.Map{
						"201": okResp("Role berhasil ditetapkan ke user", envelopeSchema(refSchema("UserRole"), false)),
						"400": errResp("userId dan roleId wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
					},
				},
			},
			"/api/v1/admin/user-roles/{id}": fiber.Map{
				"delete": fiber.Map{
					"summary":     "Cabut assignment role user",
					"description": "Memerlukan permission RBAC `admin.manage`. Mutasi dicatat ke `audit_logs`.",
					"responses": fiber.Map{
						"200": okResp("Role berhasil dicabut", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "revoked": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
						"404": errResp("Penetapan role tidak ditemukan"),
					},
				},
			},
			"/api/v1/admin/parent-links": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar relasi orang tua-anak",
					"description": "Memerlukan permission RBAC `admin.manage`.",
					"parameters":  append(paginationParams(), queryParam("parentUserId", "string", "Filter berdasarkan ID user orang tua", false)),
					"responses": fiber.Map{
						"200": okResp("Daftar relasi orang tua-anak berpaginasi", envelopeSchema(arrayRefSchema("ParentStudentLink"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat relasi orang tua-anak",
					"description": "Memerlukan permission RBAC `admin.manage`. Mutasi dicatat ke `audit_logs`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"parentUserId", "studentProfileId"},
						"properties": fiber.Map{
							"parentUserId":     fiber.Map{"type": "string"},
							"studentProfileId": fiber.Map{"type": "string"},
							"relationship":     fiber.Map{"type": "string", "example": "GUARDIAN"},
							"isPrimary":        fiber.Map{"type": "boolean"},
						},
					}),
					"responses": fiber.Map{
						"201": okResp("Relasi orang tua-anak berhasil disimpan", envelopeSchema(refSchema("ParentStudentLink"), false)),
						"400": errResp("parentUserId dan studentProfileId wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
					},
				},
			},
			"/api/v1/admin/parent-links/{id}": fiber.Map{
				"delete": fiber.Map{
					"summary":     "Hapus relasi orang tua-anak",
					"description": "Memerlukan permission RBAC `admin.manage`. Mutasi dicatat ke `audit_logs`.",
					"responses": fiber.Map{
						"200": okResp("Relasi orang tua-anak dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
						"404": errResp("Relasi orang tua-anak tidak ditemukan"),
					},
				},
			},
			"/api/v1/admin/audit-logs": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar audit log keamanan berpaginasi",
					"description": "Memerlukan permission RBAC `admin.manage`.",
					"parameters": append(paginationParams(),
						queryParam("action", "string", "Filter kode aksi audit", false),
						queryParam("user_id", "string", "Filter ID aktor user", false),
						queryParam("dateFrom", "string", "Filter tanggal awal (YYYY-MM-DD)", false),
						queryParam("dateTo", "string", "Filter tanggal akhir (YYYY-MM-DD)", false),
					),
					"responses": fiber.Map{
						"200": okResp("Daftar audit log berpaginasi", envelopeSchema(arrayRefSchema("AuditLog"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
					},
				},
			},

			// Executive (Kepala Sekolah)
			"/api/v1/executive/kpi": fiber.Map{
				"get": fiber.Map{
					"summary":     "KPI ringkas Kepala Sekolah",
					"description": "Memerlukan permission RBAC `executive.view`.",
					"responses": fiber.Map{
						"200": okResp("KPI eksekutif sekolah", envelopeSchema(refSchema("ExecutiveKPI"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission executive.view"),
					},
				},
			},
			"/api/v1/executive/approvals": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar antrean approval pimpinan",
					"description": "Memerlukan permission RBAC `executive.view`.",
					"parameters":  []fiber.Map{queryParam("status", "string", "Filter status (PENDING/APPROVED/REJECTED)", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar permintaan persetujuan", envelopeSchema(arrayRefSchema("ApprovalItem"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission executive.view"),
					},
				},
			},
			"/api/v1/executive/approvals/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Setujui atau tolak approval",
					"description": "Memerlukan permission RBAC `executive.view` dan `approvals.manage`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"status"},
						"properties": fiber.Map{
							"status": fiber.Map{"type": "string", "enum": []string{"APPROVED", "REJECTED"}},
							"notes":  fiber.Map{"type": "string"},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Keputusan approval tersimpan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Status harus APPROVED atau REJECTED"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission approvals.manage"),
					},
				},
			},
			"/api/v1/executive/ews": fiber.Map{
				"get": fiber.Map{
					"summary":     "Early Warning System siswa kritis",
					"description": "Memerlukan permission RBAC `executive.view`.",
					"responses": fiber.Map{
						"200": okResp("Daftar peringatan dini siswa berisiko", envelopeSchema(arrayRefSchema("EWSAlert"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission executive.view"),
					},
				},
			},
			"/api/v1/executive/supervisions": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar supervisi/PKKS",
					"description": "Memerlukan permission RBAC `executive.view`.",
					"parameters":  []fiber.Map{queryParam("academicYear", "string", "Filter tahun ajaran (mis. 2026/2027)", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar supervisi/PKKS", envelopeSchema(arrayRefSchema("SupervisionRecord"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission executive.view"),
					},
				},
				"post": fiber.Map{
					"summary":     "Jadwalkan supervisi/PKKS",
					"description": "Memerlukan permission RBAC `executive.view` dan `approvals.manage`.",
					"requestBody": jsonBody(refSchema("SupervisionRecord")),
					"responses": fiber.Map{
						"201": okResp("Jadwal supervisi/PKKS tersimpan", envelopeSchema(refSchema("SupervisionRecord"), false)),
						"400": errResp("Validasi field supervisi gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission approvals.manage"),
					},
				},
			},
			"/api/v1/executive/supervisions/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Update hasil/status supervisi/PKKS",
					"description": "Memerlukan permission RBAC `executive.view` dan `approvals.manage`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"status"},
						"properties": fiber.Map{
							"score":  fiber.Map{"type": "number", "nullable": true},
							"notes":  fiber.Map{"type": "string", "nullable": true},
							"status": fiber.Map{"type": "string"},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Supervisi diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Field status wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission approvals.manage"),
						"404": errResp("Data supervisi tidak ditemukan"),
					},
				},
			},

			// Curriculum (Wakasek Kurikulum)
			"/api/v1/curriculum/schedules": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar jadwal pelajaran",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters": []fiber.Map{
						queryParam("classId", "string", "Filter berdasarkan ID kelas", false),
						queryParam("teacherId", "string", "Filter berdasarkan ID guru", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar jadwal pelajaran", envelopeSchema(arrayRefSchema("ScheduleItem"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat jadwal anti-bentrok",
					"description": "Memerlukan permission RBAC `schedules.manage`. Memvalidasi bentrok kelas, guru, dan ruang.",
					"requestBody": jsonBody(refSchema("ScheduleItem")),
					"responses": fiber.Map{
						"201": okResp("Jadwal berhasil disimpan", envelopeSchema(refSchema("ScheduleItem"), false)),
						"400": errResp("Data jadwal wajib diisi lengkap"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission schedules.manage"),
						"409": errResp("Jadwal bentrok dengan kelas, guru, atau ruang lain"),
					},
				},
			},
			"/api/v1/curriculum/schedules/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit jadwal pelajaran anti-bentrok",
					"description": "Memerlukan permission RBAC `schedules.manage`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"dayOfWeek", "startTime", "endTime"},
						"properties": fiber.Map{
							"roomName":  fiber.Map{"type": "string"},
							"dayOfWeek": fiber.Map{"type": "integer", "minimum": 1, "maximum": 7},
							"startTime": fiber.Map{"type": "string", "example": "07:00"},
							"endTime":   fiber.Map{"type": "string", "example": "08:30"},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Jadwal diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("dayOfWeek (1-7), startTime, dan endTime wajib valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission schedules.manage"),
						"404": errResp("Jadwal tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus jadwal pelajaran",
					"description": "Memerlukan permission RBAC `schedules.manage`.",
					"responses": fiber.Map{
						"200": okResp("Jadwal dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission schedules.manage"),
						"404": errResp("Jadwal tidak ditemukan"),
					},
				},
			},
			"/api/v1/curriculum/teaching-documents": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar perangkat ajar guru",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  []fiber.Map{queryParam("status", "string", "Filter status (SUBMITTED/APPROVED/REJECTED)", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar perangkat ajar", envelopeSchema(arrayRefSchema("TeachingDocumentSummary"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/curriculum/teaching-documents/{id}/verify": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Verifikasi perangkat ajar guru",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"requestBody": jsonBody(fiber.Map{
						"type":       "object",
						"required":   []string{"status"},
						"properties": fiber.Map{"status": fiber.Map{"type": "string", "enum": []string{"APPROVED", "REJECTED"}}},
					}),
					"responses": fiber.Map{
						"200": okResp("Status verifikasi diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Status verifikasi harus APPROVED atau REJECTED"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
			},
			"/api/v1/curriculum/report-cards/progress": fiber.Map{
				"get": fiber.Map{
					"summary":     "Progres pengisian e-Rapor",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Progres e-Rapor per kelas", envelopeSchema(arrayRefSchema("ReportCardProgress"), false)),
						"400": errResp("Parameter semester harus bernilai 1 atau 2"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/curriculum/exam-grades/import": fiber.Map{
				"post": fiber.Map{
					"summary":     "Bulk import nilai ujian (PTS/UTS/PAS/PAT/UAS)",
					"description": "Memasukkan maksimal 1.000 baris nilai ujian secara batch idempoten (`pgx.Batch`).",
					"requestBody": jsonBody(fiber.Map{
						"type":       "object",
						"required":   []string{"items"},
						"properties": fiber.Map{"items": arrayRefSchema("ExamGradeRow")},
					}),
					"responses": fiber.Map{
						"200": okResp("Ringkasan hasil bulk import nilai ujian", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"inserted": fiber.Map{"type": "integer"}, "failed": fiber.Map{"type": "integer"}, "errors": fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}}}}, false)),
						"400": errResp("Batch kosong atau melebihi 1.000 baris"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/curriculum/exam-grades/sync-moodle": fiber.Map{
				"post": fiber.Map{
					"summary":     "Tarik nilai mentah dari Moodle ke exam_grades",
					"description": "Menarik nilai mentah langsung dari `gradereport_user_get_grade_items` Moodle 5.3 tanpa pembobotan/pengolahan nilai.",
					"requestBody": jsonBody(refSchema("MoodleGradeSyncRequest")),
					"responses": fiber.Map{
						"200": okResp("Ringkasan sinkronisasi nilai Moodle", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"synced": fiber.Map{"type": "integer"}, "skipped": fiber.Map{"type": "integer"}, "cache": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Validasi parameter sync gagal"),
						"401": errResp("Tidak terautentikasi"),
						"502": errResp("Moodle tidak tersedia atau payload tidak valid"),
						"503": errResp("Integrasi Moodle belum dikonfigurasi"),
					},
				},
			},
			"/api/v1/curriculum/academic-years": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar tahun ajaran & semester aktif",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"responses": fiber.Map{
						"200": okResp("Daftar tahun ajaran", envelopeSchema(arrayRefSchema("AcademicYearRecord"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah tahun ajaran baru",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"requestBody": jsonBody(refSchema("AcademicYearRecord")),
					"responses": fiber.Map{
						"201": okResp("Tahun ajaran dibuat", envelopeSchema(refSchema("AcademicYearRecord"), false)),
						"400": errResp("Validasi gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
			},
			"/api/v1/curriculum/academic-years/{id}/activate": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Aktifkan tahun ajaran & semester secara atomik",
					"description": "Memerlukan permission RBAC `curriculum.manage`. Menonaktifkan tahun ajaran lain dalam 1 transaksi DB.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"activeSemester"}, "properties": fiber.Map{"activeSemester": fiber.Map{"type": "integer", "enum": []int{1, 2}}}}),
					"responses": fiber.Map{
						"200": okResp("Tahun ajaran diaktifkan", envelopeSchema(refSchema("AcademicYearRecord"), false)),
						"400": errResp("activeSemester harus 1 atau 2"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"404": errResp("Tahun ajaran tidak ditemukan"),
					},
				},
			},
			"/api/v1/curriculum/classes": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar rombel/kelas",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  []fiber.Map{queryParam("academicYear", "string", "Filter tahun ajaran", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar kelas", envelopeSchema(arrayRefSchema("ClassRecord"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah rombel/kelas baru",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"requestBody": jsonBody(refSchema("ClassRecord")),
					"responses": fiber.Map{
						"201": okResp("Kelas dibuat", envelopeSchema(refSchema("ClassRecord"), false)),
						"400": errResp("name, academicYear, dan gradeLevel (7–9) wajib valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
			},
			"/api/v1/curriculum/classes/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit data rombel/kelas",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"requestBody": jsonBody(refSchema("ClassRecord")),
					"responses": fiber.Map{
						"200": okResp("Kelas diperbarui", envelopeSchema(refSchema("ClassRecord"), false)),
						"400": errResp("Validasi gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"404": errResp("Kelas tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus rombel/kelas",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"responses": fiber.Map{
						"200": okResp("Kelas dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"404": errResp("Kelas tidak ditemukan"),
					},
				},
			},
			"/api/v1/curriculum/classes/promote": fiber.Map{
				"post": fiber.Map{
					"summary":     "Kenaikan kelas atau kelulusan massal",
					"description": "Memerlukan permission RBAC `curriculum.manage`. Memindahkan `student_profiles.current_class_id` atau mengubah status ke `GRADUATED` dalam 1 transaksi DB.",
					"requestBody": jsonBody(refSchema("PromoteClassesInput")),
					"responses": fiber.Map{
						"200": okResp("Kenaikan kelas/kelulusan selesai", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"sourceClassId": fiber.Map{"type": "string"}, "targetClassId": fiber.Map{"type": "string"}, "graduate": fiber.Map{"type": "boolean"}, "affected": fiber.Map{"type": "integer", "format": "int64"}}}, false)),
						"400": errResp("Validasi kelas asal/tujuan gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
			},
			"/api/v1/curriculum/subjects": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar mata pelajaran",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  []fiber.Map{queryParam("activeOnly", "boolean", "Filter hanya mapel aktif", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar mata pelajaran", envelopeSchema(arrayRefSchema("SubjectRecord"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah mata pelajaran baru",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"requestBody": jsonBody(refSchema("SubjectRecord")),
					"responses": fiber.Map{
						"201": okResp("Mata pelajaran dibuat", envelopeSchema(refSchema("SubjectRecord"), false)),
						"400": errResp("code dan name wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
			},
			"/api/v1/curriculum/subjects/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit mata pelajaran",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"requestBody": jsonBody(refSchema("SubjectRecord")),
					"responses": fiber.Map{
						"200": okResp("Mata pelajaran diperbarui", envelopeSchema(refSchema("SubjectRecord"), false)),
						"400": errResp("code dan name wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"404": errResp("Mata pelajaran tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus mata pelajaran",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"responses": fiber.Map{
						"200": okResp("Mata pelajaran dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"404": errResp("Mata pelajaran tidak ditemukan"),
					},
				},
			},
			"/api/v1/curriculum/overview": fiber.Map{
				"get": fiber.Map{
					"summary":     "Ringkasan dashboard Wakasek Kurikulum",
					"description": "Memerlukan permission `curriculum.manage`.",
					"responses": fiber.Map{
						"200": okResp("Ringkasan kurikulum", envelopeSchema(refSchema("CurriculumOverview"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
			},
			"/api/v1/curriculum/teaching-assignments": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar pembagian tugas mengajar (SK Mengajar)",
					"description": "Memerlukan permission `curriculum.manage`.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
						queryParam("teacherId", "string", "Filter ID guru", false),
						queryParam("classId", "string", "Filter ID kelas", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar penugasan mengajar", envelopeSchema(arrayRefSchema("TeachingAssignment"), false)),
						"400": errResp("Parameter semester tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tetapkan guru pengampu & jumlah JP mingguan",
					"description": "Memerlukan permission `curriculum.manage`. Mengembalikan `409 Conflict` bila mapel pada kelas tersebut sudah memiliki guru pengampu.",
					"requestBody": jsonBody(refSchema("TeachingAssignmentInput")),
					"responses": fiber.Map{
						"201": okResp("Penugasan mengajar tersimpan", envelopeSchema(refSchema("TeachingAssignment"), false)),
						"400": errResp("Input penugasan tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"409": errResp("Mapel pada kelas sudah memiliki guru pengampu"),
					},
				},
			},
			"/api/v1/curriculum/teaching-assignments/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Ubah guru pengampu atau beban JP mingguan",
					"description": "Memerlukan permission `curriculum.manage`.",
					"requestBody": jsonBody(refSchema("TeachingAssignmentUpdateInput")),
					"responses": fiber.Map{
						"200": okResp("Penugasan diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Input tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"404": errResp("Penugasan tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus penugasan mengajar",
					"description": "Memerlukan permission `curriculum.manage`.",
					"responses": fiber.Map{
						"200": okResp("Penugasan dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"404": errResp("Penugasan tidak ditemukan"),
					},
				},
			},
			"/api/v1/curriculum/teacher-workloads": fiber.Map{
				"get": fiber.Map{
					"summary":     "Rekap total beban JP per guru",
					"description": "Memerlukan permission `curriculum.manage`. Menyertakan flag `meetsMin24Hours`.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Rekap beban JP guru", envelopeSchema(arrayRefSchema("TeacherWorkloadSummary"), false)),
						"400": errResp("Parameter semester tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
			},
			"/api/v1/curriculum/exam-schedules": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar jadwal ujian & pengawas ruang",
					"description": "Mendukung filter `academicYear`, `semester`, `examType`, `gradeLevel`, dan `examDate`.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
						queryParam("examType", "string", "Filter jenis ujian (PTS/UTS/PAS/PAT/UAS)", false),
						queryParam("gradeLevel", "integer", "Filter tingkat kelas (7/8/9)", false),
						queryParam("examDate", "string", "Filter tanggal YYYY-MM-DD", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar jadwal ujian", envelopeSchema(arrayRefSchema("ExamSchedule"), false)),
						"400": errResp("Filter examType tidak valid"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat jadwal ujian anti-bentrok",
					"description": "Memerlukan permission `schedules.manage`. Mengembalikan `409 EXAM_SCHEDULE_CONFLICT` bila ruang atau pengawas bentrok.",
					"requestBody": jsonBody(refSchema("ExamScheduleInput")),
					"responses": fiber.Map{
						"201": okResp("Jadwal ujian tersimpan", envelopeSchema(refSchema("ExamSchedule"), false)),
						"400": errResp("Input jadwal ujian tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission schedules.manage"),
						"409": errResp("EXAM_SCHEDULE_CONFLICT"),
					},
				},
			},
			"/api/v1/curriculum/exam-schedules/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit jadwal/ruang/pengawas ujian",
					"description": "Memerlukan permission `schedules.manage` dengan validasi anti-bentrok ruang & pengawas.",
					"requestBody": jsonBody(refSchema("ExamScheduleUpdateInput")),
					"responses": fiber.Map{
						"200": okResp("Jadwal ujian diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Format jadwal tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission schedules.manage"),
						"404": errResp("Jadwal ujian tidak ditemukan"),
						"409": errResp("EXAM_SCHEDULE_CONFLICT"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus jadwal ujian",
					"description": "Memerlukan permission `schedules.manage`.",
					"responses": fiber.Map{
						"200": okResp("Jadwal ujian dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission schedules.manage"),
						"404": errResp("Jadwal ujian tidak ditemukan"),
					},
				},
			},
			"/api/v1/curriculum/report-cards/publish": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Publikasi massal e-Rapor",
					"description": "Memerlukan permission `curriculum.manage`. Mengubah `is_published = true` agar dapat diakses Siswa dan Orang Tua.",
					"requestBody": jsonBody(refSchema("ReportCardsPublishInput")),
					"responses": fiber.Map{
						"200": okResp("e-Rapor dipublikasikan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"academicYear": fiber.Map{"type": "string"}, "semester": fiber.Map{"type": "integer"}, "classId": fiber.Map{"type": "string"}, "published": fiber.Map{"type": "integer", "format": "int64"}}}, false)),
						"400": errResp("academicYear atau semester tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
			},
			"/api/v1/curriculum/report-cards/generate-pdf": fiber.Map{
				"post": fiber.Map{
					"summary":     "Enqueue generate PDF e-Rapor (asinkron)",
					"description": "Memerlukan permission `curriculum.manage`. Mendorong job `GENERATE_RAPOR_PDF` ke Redis `queue:jobs:async`.",
					"requestBody": jsonBody(refSchema("ReportCardGeneratePDFInput")),
					"responses": fiber.Map{
						"202": okResp("Job generate PDF diterima", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"queued": fiber.Map{"type": "boolean"}, "jobId": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Wajib mengisi studentId atau classId serta semester 1/2"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"503": errResp("Antrean Redis worker belum tersedia"),
					},
				},
			},
			"/api/v1/curriculum/journals/compliance": fiber.Map{
				"get": fiber.Map{
					"summary":     "Rekap kepatuhan pengisian jurnal mengajar",
					"description": "Memerlukan permission `curriculum.manage`. Membandingkan jumlah jadwal vs jurnal terisi per guru.",
					"parameters": []fiber.Map{
						queryParam("dateFrom", "string", "Tanggal awal YYYY-MM-DD", false),
						queryParam("dateTo", "string", "Tanggal akhir YYYY-MM-DD", false),
						queryParam("teacherId", "string", "Filter ID guru", false),
					},
					"responses": fiber.Map{
						"200": okResp("Rekap kepatuhan jurnal", envelopeSchema(arrayRefSchema("JournalComplianceRow"), false)),
						"400": errResp("Format tanggal tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
			},
			"/api/v1/curriculum/duty-schedules": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar jadwal Guru Piket",
					"description": "Memerlukan permission `schedules.manage`. Mendukung filter `academicYear`, `semester`, dan `dayOfWeek`.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
						queryParam("dayOfWeek", "integer", "Filter hari (1=Senin s.d. 6=Sabtu)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar jadwal Guru Piket", envelopeSchema(arrayRefSchema("DutyTeacherSchedule"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission schedules.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tetapkan Guru Piket harian",
					"description": "Memerlukan permission `schedules.manage`. Mengembalikan `409 Conflict` bila guru sudah terjadwal pada hari yang sama.",
					"requestBody": jsonBody(refSchema("DutyTeacherScheduleInput")),
					"responses": fiber.Map{
						"201": okResp("Jadwal Guru Piket tersimpan", envelopeSchema(refSchema("DutyTeacherSchedule"), false)),
						"400": errResp("Input jadwal tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission schedules.manage"),
						"409": errResp("Guru sudah terjadwal piket pada hari tersebut"),
					},
				},
			},
			"/api/v1/curriculum/duty-schedules/{id}": fiber.Map{
				"delete": fiber.Map{
					"summary":     "Hapus jadwal Guru Piket",
					"description": "Memerlukan permission `schedules.manage`.",
					"responses": fiber.Map{
						"200": okResp("Jadwal Guru Piket dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission schedules.manage"),
						"404": errResp("Jadwal Guru Piket tidak ditemukan"),
					},
				},
			},
			"/api/v1/curriculum/calendar": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar agenda kalender akademik",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("year", "integer", "Filter tahun (2000–2100)", false),
						queryParam("month", "integer", "Filter bulan (1–12)", false),
						queryParam("category", "string", "HOLIDAY/EXAM/SCHOOL_EVENT/REPORT_CARD", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar agenda kalender", envelopeSchema(arrayRefSchema("CalendarEvent"), false)),
						"400": errResp("Parameter filter tidak valid"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah agenda kalender akademik",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"requestBody": jsonBody(refSchema("CalendarEvent")),
					"responses": fiber.Map{
						"201": okResp("Agenda kalender dibuat", envelopeSchema(refSchema("CalendarEvent"), false)),
						"400": errResp("Validasi field agenda gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
					},
				},
			},
			"/api/v1/curriculum/calendar/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit agenda kalender akademik",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"requestBody": jsonBody(refSchema("CalendarEvent")),
					"responses": fiber.Map{
						"200": okResp("Agenda kalender diperbarui", envelopeSchema(refSchema("CalendarEvent"), false)),
						"400": errResp("Validasi field agenda gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"404": errResp("Agenda kalender tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus agenda kalender akademik",
					"description": "Memerlukan permission RBAC `curriculum.manage`.",
					"responses": fiber.Map{
						"200": okResp("Agenda kalender dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission curriculum.manage"),
						"404": errResp("Agenda kalender tidak ditemukan"),
					},
				},
			},

			// Student Affairs (Wakasek Kesiswaan)
			"/api/v1/student-affairs/attendances": fiber.Map{
				"post": fiber.Map{
					"summary":     "Catat/update presensi harian siswa",
					"description": "Memerlukan permission RBAC `attendance.write`.",
					"requestBody": jsonBody(refSchema("AttendanceInput")),
					"responses": fiber.Map{
						"200": okResp("Presensi berhasil disimpan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"message": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("studentProfileId, date, dan status wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission attendance.write"),
					},
				},
			},
			"/api/v1/student-affairs/attendances/summary": fiber.Map{
				"get": fiber.Map{
					"summary":     "Ringkasan presensi siswa",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  []fiber.Map{queryParam("date", "string", "Tanggal presensi (YYYY-MM-DD, default hari ini)", false)},
					"responses": fiber.Map{
						"200": okResp("Ringkasan presensi harian", envelopeSchema(refSchema("AttendanceSummary"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/student-affairs/leave-requests": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar pengajuan izin siswa",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  []fiber.Map{queryParam("status", "string", "Filter status izin", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar pengajuan izin", envelopeSchema(arrayRefSchema("LeaveRequest"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/student-affairs/leave-requests/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Validasi/approval izin siswa oleh Kesiswaan",
					"description": "Memerlukan permission RBAC `students.manage`.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"status"}, "properties": fiber.Map{"status": fiber.Map{"type": "string", "enum": []string{"APPROVED", "REJECTED"}}}}),
					"responses": fiber.Map{
						"200": okResp("Status izin diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Status harus APPROVED atau REJECTED"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
						"404": errResp("Pengajuan izin tidak ditemukan"),
					},
				},
			},
			"/api/v1/student-affairs/overview": fiber.Map{
				"get": fiber.Map{
					"summary":     "Ringkasan dashboard Wakasek Kesiswaan",
					"description": "Memerlukan permission `students.manage`.",
					"responses": fiber.Map{
						"200": okResp("Ringkasan kesiswaan", envelopeSchema(refSchema("StudentAffairsOverview"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
					},
				},
			},
			"/api/v1/student-affairs/discipline-points/watchlist": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar siswa melewati ambang poin pelanggaran",
					"description": "Memerlukan permission `discipline.manage`.",
					"parameters":  []fiber.Map{queryParam("minPoints", "integer", "Ambang batas minimal poin pelanggaran (default 50)", false)},
					"responses": fiber.Map{
						"200": okResp("Watchlist kedisiplinan", envelopeSchema(arrayRefSchema("DisciplineWatchlistItem"), false)),
						"400": errResp("Parameter minPoints tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
					},
				},
			},
			"/api/v1/student-affairs/discipline-actions": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar SP1–SP3 & panggilan orang tua",
					"description": "Memerlukan permission `discipline.manage`.",
					"parameters": []fiber.Map{
						queryParam("studentProfileId", "string", "Filter ID profil siswa", false),
						queryParam("actionType", "string", "Filter jenis tindakan (SP1/SP2/SP3/PARENT_CALL/SUSPENSION)", false),
						queryParam("status", "string", "Filter status (ISSUED/DELIVERED/RESOLVED)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar tindak lanjut kedisiplinan", envelopeSchema(arrayRefSchema("DisciplineAction"), false)),
						"400": errResp("Filter actionType atau status tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Terbitkan SP atau jadwalkan panggilan orang tua",
					"description": "Memerlukan permission `discipline.manage`. Otomatis menghitung `totalPointsAtIssue` dari tabel `discipline_points`.",
					"requestBody": jsonBody(refSchema("DisciplineActionInput")),
					"responses": fiber.Map{
						"201": okResp("Tindak lanjut diterbitkan", envelopeSchema(refSchema("DisciplineAction"), false)),
						"400": errResp("Input tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
					},
				},
			},
			"/api/v1/student-affairs/discipline-actions/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Update status & catatan hasil pertemuan SP/panggilan",
					"description": "Memerlukan permission `discipline.manage`.",
					"requestBody": jsonBody(refSchema("DisciplineActionUpdateInput")),
					"responses": fiber.Map{
						"200": okResp("Tindak lanjut diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Status tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
						"404": errResp("Tindak lanjut tidak ditemukan"),
					},
				},
			},
			"/api/v1/student-affairs/discipline-points": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar poin kedisiplinan",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  []fiber.Map{queryParam("studentProfileId", "string", "Filter ID siswa", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar poin kedisiplinan", envelopeSchema(arrayRefSchema("DisciplinePoint"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Catat poin kedisiplinan",
					"description": "Memerlukan permission RBAC `discipline.manage`.",
					"requestBody": jsonBody(refSchema("DisciplinePoint")),
					"responses": fiber.Map{
						"201": okResp("Poin kedisiplinan tersimpan", envelopeSchema(refSchema("DisciplinePoint"), false)),
						"400": errResp("Data poin kedisiplinan wajib diisi lengkap"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
					},
				},
			},
			"/api/v1/student-affairs/discipline-points/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit poin kedisiplinan",
					"description": "Memerlukan permission RBAC `discipline.manage`.",
					"requestBody": jsonBody(refSchema("DisciplinePoint")),
					"responses": fiber.Map{
						"200": okResp("Poin diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Validasi field gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
						"404": errResp("Data poin tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus poin kedisiplinan",
					"description": "Memerlukan permission RBAC `discipline.manage`.",
					"responses": fiber.Map{
						"200": okResp("Poin dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
						"404": errResp("Data poin tidak ditemukan"),
					},
				},
			},
			"/api/v1/student-affairs/extracurriculars/{id}/attendances": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar presensi latihan ekstrakurikuler",
					"description": "Memerlukan permission `extracurriculars.manage`.",
					"parameters": []fiber.Map{
						queryParam("date", "string", "Filter tanggal YYYY-MM-DD", false),
						queryParam("year", "integer", "Filter tahun", false),
						queryParam("month", "integer", "Filter bulan (1–12)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar presensi ekskul", envelopeSchema(arrayRefSchema("ExtracurricularAttendance"), false)),
						"400": errResp("Format filter tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission extracurriculars.manage"),
					},
				},
			},
			"/api/v1/student-affairs/extracurriculars/{id}/attendances/batch": fiber.Map{
				"post": fiber.Map{
					"summary":     "Input/upsert presensi satu sesi latihan ekskul (batch)",
					"description": "Memerlukan permission `extracurriculars.manage`.",
					"requestBody": jsonBody(refSchema("ExtracurricularAttendanceBatchInput")),
					"responses": fiber.Map{
						"200": okResp("Presensi batch ekskul tersimpan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"extracurricularId": fiber.Map{"type": "string"}, "sessionDate": fiber.Map{"type": "string"}, "saved": fiber.Map{"type": "integer"}}}, false)),
						"400": errResp("Input presensi tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission extracurriculars.manage"),
					},
				},
			},
			"/api/v1/student-affairs/extracurriculars/{id}/grades": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar nilai predikat anggota ekskul",
					"description": "Memerlukan permission `extracurriculars.manage`.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar nilai predikat ekskul", envelopeSchema(arrayRefSchema("ExtracurricularGrade"), false)),
						"400": errResp("Filter semester tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission extracurriculars.manage"),
					},
				},
			},
			"/api/v1/student-affairs/extracurriculars/{id}/grades/batch": fiber.Map{
				"post": fiber.Map{
					"summary":     "Input/upsert nilai predikat ekskul (A/B/C/D) untuk e-Rapor",
					"description": "Memerlukan permission `extracurriculars.manage`.",
					"requestBody": jsonBody(refSchema("ExtracurricularGradeBatchInput")),
					"responses": fiber.Map{
						"200": okResp("Nilai predikat ekskul tersimpan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"extracurricularId": fiber.Map{"type": "string"}, "academicYear": fiber.Map{"type": "string"}, "semester": fiber.Map{"type": "integer"}, "saved": fiber.Map{"type": "integer"}}}, false)),
						"400": errResp("Predikat atau payload tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission extracurriculars.manage"),
					},
				},
			},
			"/api/v1/student-affairs/events": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar kegiatan kesiswaan (OSIS/MPK/LDKS/Upacara)",
					"description": "Mendukung filter `organizer` dan `status`.",
					"parameters": []fiber.Map{
						queryParam("organizer", "string", "Filter penyelenggara (OSIS/MPK/PASKIBRA/PRAMUKA/SCHOOL)", false),
						queryParam("status", "string", "Filter status kegiatan", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar kegiatan kesiswaan", envelopeSchema(arrayRefSchema("StudentEvent"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat kegiatan kesiswaan baru",
					"description": "Memerlukan permission `students.manage` atau `extracurriculars.manage`.",
					"requestBody": jsonBody(refSchema("StudentEventInput")),
					"responses": fiber.Map{
						"201": okResp("Kegiatan kesiswaan tersimpan", envelopeSchema(refSchema("StudentEvent"), false)),
						"400": errResp("Input kegiatan tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin students.manage atau extracurriculars.manage"),
					},
				},
			},
			"/api/v1/student-affairs/events/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Perbarui kegiatan kesiswaan",
					"description": "Memerlukan permission `students.manage` atau `extracurriculars.manage`.",
					"requestBody": jsonBody(refSchema("StudentEventUpdateInput")),
					"responses": fiber.Map{
						"200": okResp("Kegiatan diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Input tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin students.manage atau extracurriculars.manage"),
						"404": errResp("Kegiatan tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus kegiatan kesiswaan",
					"description": "Memerlukan permission `students.manage` atau `extracurriculars.manage`.",
					"responses": fiber.Map{
						"200": okResp("Kegiatan dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin students.manage atau extracurriculars.manage"),
						"404": errResp("Kegiatan tidak ditemukan"),
					},
				},
			},
			"/api/v1/student-affairs/extracurriculars": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar ekstrakurikuler",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"responses": fiber.Map{
						"200": okResp("Daftar ekstrakurikuler", envelopeSchema(arrayRefSchema("ExtracurricularItem"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah ekstrakurikuler",
					"description": "Memerlukan permission RBAC `extracurriculars.manage`.",
					"requestBody": jsonBody(refSchema("ExtracurricularItem")),
					"responses": fiber.Map{
						"201": okResp("Ekstrakurikuler dibuat", envelopeSchema(refSchema("ExtracurricularItem"), false)),
						"400": errResp("Nama ekstrakurikuler wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission extracurriculars.manage"),
					},
				},
			},
			"/api/v1/student-affairs/extracurriculars/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit ekstrakurikuler",
					"description": "Memerlukan permission RBAC `extracurriculars.manage`.",
					"requestBody": jsonBody(refSchema("ExtracurricularItem")),
					"responses": fiber.Map{
						"200": okResp("Ekstrakurikuler diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Nama ekstrakurikuler wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission extracurriculars.manage"),
						"404": errResp("Ekstrakurikuler tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus ekstrakurikuler",
					"description": "Memerlukan permission RBAC `extracurriculars.manage`.",
					"responses": fiber.Map{
						"200": okResp("Ekstrakurikuler dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission extracurriculars.manage"),
						"404": errResp("Ekstrakurikuler tidak ditemukan"),
					},
				},
			},
			"/api/v1/student-affairs/extracurriculars/{id}/members": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar anggota ekstrakurikuler",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"responses": fiber.Map{
						"200": okResp("Daftar anggota ekstrakurikuler", envelopeSchema(arrayRefSchema("ExtracurricularMember"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah anggota ekstrakurikuler",
					"description": "Memerlukan permission RBAC `extracurriculars.manage`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"studentProfileId", "academicYear"},
						"properties": fiber.Map{
							"studentProfileId": fiber.Map{"type": "string"},
							"academicYear":     fiber.Map{"type": "string"},
							"role":             fiber.Map{"type": "string", "example": "MEMBER"},
						},
					}),
					"responses": fiber.Map{
						"201": okResp("Anggota ditambahkan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"added": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("studentProfileId dan academicYear wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission extracurriculars.manage"),
					},
				},
			},
			"/api/v1/student-affairs/extracurriculars/{id}/members/{studentId}": fiber.Map{
				"delete": fiber.Map{
					"summary":     "Keluarkan anggota ekstrakurikuler",
					"description": "Memerlukan permission RBAC `extracurriculars.manage`.",
					"responses": fiber.Map{
						"200": okResp("Anggota dikeluarkan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"removed": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission extracurriculars.manage"),
						"404": errResp("Anggota tidak ditemukan"),
					},
				},
			},
			"/api/v1/student-affairs/achievements": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar prestasi siswa",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  []fiber.Map{queryParam("studentProfileId", "string", "Filter ID siswa", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar prestasi siswa", envelopeSchema(arrayRefSchema("StudentAchievement"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Catat prestasi siswa",
					"description": "Memerlukan permission RBAC `discipline.manage`.",
					"requestBody": jsonBody(refSchema("StudentAchievement")),
					"responses": fiber.Map{
						"201": okResp("Prestasi siswa tersimpan", envelopeSchema(refSchema("StudentAchievement"), false)),
						"400": errResp("Data prestasi wajib diisi lengkap"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
					},
				},
			},
			"/api/v1/student-affairs/achievements/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit prestasi siswa",
					"description": "Memerlukan permission RBAC `discipline.manage`.",
					"requestBody": jsonBody(refSchema("StudentAchievement")),
					"responses": fiber.Map{
						"200": okResp("Prestasi diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Format JSON tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
						"404": errResp("Prestasi tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus prestasi siswa",
					"description": "Memerlukan permission RBAC `discipline.manage`.",
					"responses": fiber.Map{
						"200": okResp("Prestasi dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
						"404": errResp("Prestasi tidak ditemukan"),
					},
				},
			},
			"/api/v1/student-affairs/ppdb-mpls": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar peserta PPDB/MPLS",
					"description": "Memerlukan permission RBAC `students.manage`.",
					"parameters": []fiber.Map{
						queryParam("programType", "string", "Filter jenis program (PPDB/MPLS)", false),
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar peserta PPDB/MPLS", envelopeSchema(arrayRefSchema("PPDBMPLSRecord"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah peserta PPDB/MPLS",
					"description": "Memerlukan permission RBAC `students.manage`.",
					"requestBody": jsonBody(refSchema("PPDBMPLSRecord")),
					"responses": fiber.Map{
						"201": okResp("Data PPDB/MPLS tersimpan", envelopeSchema(refSchema("PPDBMPLSRecord"), false)),
						"400": errResp("fullName, programType (PPDB/MPLS), dan academicYear wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
					},
				},
			},
			"/api/v1/student-affairs/ppdb-mpls/{id}/status": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Update status peserta PPDB/MPLS",
					"description": "Memerlukan permission RBAC `students.manage`.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"status"}, "properties": fiber.Map{"status": fiber.Map{"type": "string"}}}),
					"responses": fiber.Map{
						"200": okResp("Status PPDB/MPLS diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Format JSON tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
						"404": errResp("Data PPDB/MPLS tidak ditemukan"),
					},
				},
			},
			"/api/v1/student-affairs/counseling-referrals": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar rujukan Kesiswaan ke BK",
					"description": "Memerlukan permission RBAC `discipline.manage` (tanpa membuka privasi counseling_logs).",
					"parameters":  []fiber.Map{queryParam("status", "string", "Filter status rujukan (OPEN/ACCEPTED/CLOSED)", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar rujukan BK", envelopeSchema(arrayRefSchema("CounselingReferral"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat rujukan siswa ke BK",
					"description": "Memerlukan permission RBAC `discipline.manage`.",
					"requestBody": jsonBody(refSchema("CounselingReferral")),
					"responses": fiber.Map{
						"201": okResp("Rujukan ke BK dibuat", envelopeSchema(refSchema("CounselingReferral"), false)),
						"400": errResp("studentProfileId dan reason wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission discipline.manage"),
					},
				},
			},

			// Counseling (BK - RBAC Ketat)
			"/api/v1/counseling/logs": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar log BK (RBAC ketat)",
					"description": "Isolasi ketat: hanya role `COUNSELOR` atau permission eksplisit `counseling.read`/`counseling.write` (tanpa bypass wildcard `*`).",
					"parameters":  []fiber.Map{queryParam("studentProfileId", "string", "Filter ID siswa", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar log konseling BK", envelopeSchema(arrayRefSchema("CounselingLog"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Akses dibatasi khusus Guru BK"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat log konseling BK",
					"description": "Isolasi ketat: hanya role `COUNSELOR` atau permission eksplisit `counseling.*`.",
					"requestBody": jsonBody(refSchema("CounselingLogInput")),
					"responses": fiber.Map{
						"201": okResp("Catatan BK tersimpan", envelopeSchema(refSchema("CounselingLog"), false)),
						"400": errResp("Data log BK wajib diisi lengkap"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Akses dibatasi khusus Guru BK"),
					},
				},
			},
			"/api/v1/counseling/logs/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit log konseling BK",
					"description": "Isolasi ketat: hanya role `COUNSELOR` atau permission eksplisit `counseling.*`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"summary"},
						"properties": fiber.Map{
							"riskLevel":  fiber.Map{"type": "string", "example": "LOW"},
							"summary":    fiber.Map{"type": "string"},
							"actionPlan": fiber.Map{"type": "string", "nullable": true},
							"status":     fiber.Map{"type": "string", "example": "OPEN"},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Catatan BK diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Validasi field gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Akses dibatasi khusus Guru BK"),
						"404": errResp("Catatan BK tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus log konseling BK",
					"description": "Isolasi ketat: hanya role `COUNSELOR` atau permission eksplisit `counseling.*`.",
					"responses": fiber.Map{
						"200": okResp("Catatan BK dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Akses dibatasi khusus Guru BK"),
						"404": errResp("Catatan BK tidak ditemukan"),
					},
				},
			},
			"/api/v1/counseling/at-risk": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar rujukan siswa at-risk",
					"description": "Isolasi ketat: hanya role `COUNSELOR` atau permission eksplisit `counseling.*`.",
					"responses": fiber.Map{
						"200": okResp("Daftar siswa berisiko", envelopeSchema(arrayRefSchema("EWSAlert"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Akses dibatasi khusus Guru BK"),
					},
				},
			},
			"/api/v1/counseling/referrals/{id}/status": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Update status rujukan BK",
					"description": "Isolasi ketat: hanya role `COUNSELOR` atau permission eksplisit `counseling.*`.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"status"}, "properties": fiber.Map{"status": fiber.Map{"type": "string", "enum": []string{"OPEN", "ACCEPTED", "CLOSED"}}}}),
					"responses": fiber.Map{
						"200": okResp("Status rujukan diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Status harus OPEN, ACCEPTED, atau CLOSED"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Akses dibatasi khusus Guru BK"),
						"404": errResp("Rujukan BK tidak ditemukan"),
					},
				},
			},

			// Duty Teacher (Guru Piket)
			"/api/v1/duty-teacher/today": fiber.Map{
				"get": fiber.Map{
					"summary":     "Ringkasan operasional piket hari ini",
					"description": "Diakses oleh `TEACHER` yang terjadwal piket hari ini atau pemilik izin `curriculum.manage`/`students.manage`/`executive.view`/`*`. Mengembalikan `403 FORBIDDEN_NOT_ON_DUTY` bila tidak terjadwal.",
					"responses": fiber.Map{
						"200": okResp("Ringkasan piket hari ini", envelopeSchema(refSchema("DutyTeacherTodaySummary"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_NOT_ON_DUTY"),
					},
				},
			},
			"/api/v1/duty-teacher/teacher-absences": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar guru tidak hadir",
					"description": "Dilindungi `requireDutyTeacherAccess()`.",
					"parameters":  []fiber.Map{queryParam("date", "string", "Filter tanggal YYYY-MM-DD", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar guru tidak hadir", envelopeSchema(arrayRefSchema("TeacherAbsence"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_NOT_ON_DUTY"),
					},
				},
				"post": fiber.Map{
					"summary":     "Catat guru tidak hadir & guru pengganti",
					"description": "Dilindungi `requireDutyTeacherAccess()`. Default `absenceDate` adalah hari ini.",
					"requestBody": jsonBody(refSchema("TeacherAbsenceInput")),
					"responses": fiber.Map{
						"201": okResp("Catatan guru tidak hadir tersimpan", envelopeSchema(refSchema("TeacherAbsence"), false)),
						"400": errResp("teacherId, absenceDate, atau reason tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_NOT_ON_DUTY"),
					},
				},
			},
			"/api/v1/duty-teacher/teacher-absences/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Perbarui guru pengganti atau tugas kelas",
					"description": "Dilindungi `requireDutyTeacherAccess()`.",
					"requestBody": jsonBody(refSchema("TeacherAbsenceUpdateInput")),
					"responses": fiber.Map{
						"200": okResp("Catatan guru tidak hadir diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Format payload tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_NOT_ON_DUTY"),
						"404": errResp("Catatan guru tidak hadir tidak ditemukan"),
					},
				},
			},
			"/api/v1/duty-teacher/gate-passes": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar siswa datang terlambat / izin pulang awal",
					"description": "Dilindungi `requireDutyTeacherAccess()`.",
					"parameters": []fiber.Map{
						queryParam("date", "string", "Filter tanggal YYYY-MM-DD", false),
						queryParam("passType", "string", "Filter tipe (LATE_ENTRY/EARLY_LEAVE)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar izin gerbang siswa", envelopeSchema(arrayRefSchema("StudentGatePass"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_NOT_ON_DUTY"),
					},
				},
				"post": fiber.Map{
					"summary":     "Catat siswa datang terlambat atau izin pulang awal",
					"description": "Dilindungi `requireDutyTeacherAccess()`. Default `passDate` adalah hari ini.",
					"requestBody": jsonBody(refSchema("StudentGatePassInput")),
					"responses": fiber.Map{
						"201": okResp("Izin gerbang siswa tersimpan", envelopeSchema(refSchema("StudentGatePass"), false)),
						"400": errResp("Input izin gerbang tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_NOT_ON_DUTY"),
					},
				},
			},
			"/api/v1/duty-teacher/logs": fiber.Map{
				"get": fiber.Map{
					"summary":     "Buku tamu & jurnal kejadian piket",
					"description": "Dilindungi `requireDutyTeacherAccess()`.",
					"parameters": []fiber.Map{
						queryParam("date", "string", "Filter tanggal YYYY-MM-DD", false),
						queryParam("category", "string", "Filter kategori (INCIDENT/VISITOR/FACILITY/GENERAL)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar jurnal piket", envelopeSchema(arrayRefSchema("DutyLog"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_NOT_ON_DUTY"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah entri buku tamu atau jurnal kejadian piket",
					"description": "Dilindungi `requireDutyTeacherAccess()`. Default `logDate` adalah hari ini.",
					"requestBody": jsonBody(refSchema("DutyLogInput")),
					"responses": fiber.Map{
						"201": okResp("Entri jurnal piket tersimpan", envelopeSchema(refSchema("DutyLog"), false)),
						"400": errResp("logDate, category, atau description tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_NOT_ON_DUTY"),
					},
				},
			},
			"/api/v1/duty-teacher/logs/{id}": fiber.Map{
				"delete": fiber.Map{
					"summary":     "Hapus entri jurnal piket",
					"description": "Dilindungi `requireDutyTeacherAccess()`.",
					"responses": fiber.Map{
						"200": okResp("Entri jurnal piket dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_NOT_ON_DUTY"),
						"404": errResp("Entri jurnal piket tidak ditemukan"),
					},
				},
			},

			// Teacher (Guru)
			"/api/v1/teacher/profile": fiber.Map{
				"get": fiber.Map{
					"summary":     "Profil GTK guru yang login",
					"description": "Scoped ketat ke `p.ID` (`staff_profiles.user_id = p.ID`). Mengembalikan NIP, NUPTK, jabatan, status kepegawaian, dan ringkasan jumlah kelas/mapel yang diampu.",
					"responses": fiber.Map{
						"200": okResp("Profil GTK guru", envelopeSchema(refSchema("TeacherProfile"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"404": errResp("Profil GTK guru tidak ditemukan"),
					},
				},
			},
			"/api/v1/teacher/schedules": fiber.Map{
				"get": fiber.Map{
					"summary":     "Jadwal mengajar mingguan guru",
					"description": "Scoped ketat ke `teacher_id = p.ID`. Mendukung filter opsional hari (1–7), tahun ajaran, dan semester (1/2).",
					"parameters": []fiber.Map{
						queryParam("dayOfWeek", "integer", "Filter hari (1=Senin s.d. 7=Minggu)", false),
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Jadwal mengajar mingguan", envelopeSchema(arrayRefSchema("ScheduleItem"), false)),
						"400": errResp("Parameter dayOfWeek atau semester tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
					},
				},
			},
			"/api/v1/teacher/classes": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar unik kelas & mapel yang diampu guru",
					"description": "Scoped ketat ke `teacher_id = p.ID` berdasarkan tabel jadwal mengajar.",
					"responses": fiber.Map{
						"200": okResp("Daftar kelas & mapel", envelopeSchema(arrayRefSchema("TeacherClassAssignment"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
					},
				},
			},
			"/api/v1/teacher/classes/{classId}/students": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar siswa aktif pada kelas yang diampu guru",
					"description": "Wajib terverifikasi mengajar di `{classId}` (kecuali pemilik izin `class.all` atau `*`). Mengembalikan `403 FORBIDDEN_CLASS_ACCESS` bila tidak sesuai.",
					"responses": fiber.Map{
						"200": okResp("Daftar siswa aktif kelas", envelopeSchema(arrayRefSchema("HomeroomStudent"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CLASS_ACCESS"),
						"404": errResp("Kelas tidak ditemukan"),
					},
				},
			},
			"/api/v1/teacher/schedules/today": fiber.Map{
				"get": fiber.Map{
					"summary":     "Jadwal mengajar guru hari ini",
					"description": "Membutuhkan sesi Bearer JWT aktif (role `TEACHER`).",
					"responses": fiber.Map{
						"200": okResp("Jadwal mengajar hari ini", envelopeSchema(arrayRefSchema("ScheduleItem"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/teacher/journals": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar jurnal mengajar guru",
					"description": "Membutuhkan sesi Bearer JWT aktif (role `TEACHER`).",
					"responses": fiber.Map{
						"200": okResp("Daftar jurnal mengajar", envelopeSchema(arrayRefSchema("LessonJournal"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat jurnal mengajar",
					"description": "Membutuhkan sesi Bearer JWT aktif (role `TEACHER`).",
					"requestBody": jsonBody(refSchema("LessonJournal")),
					"responses": fiber.Map{
						"201": okResp("Jurnal mengajar tersimpan", envelopeSchema(refSchema("LessonJournal"), false)),
						"400": errResp("scheduleId, lessonDate, dan topic wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/teacher/journals/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit jurnal mengajar",
					"description": "Membutuhkan sesi Bearer JWT aktif (hanya pemilik jurnal).",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"topic"},
						"properties": fiber.Map{
							"topic":       fiber.Map{"type": "string"},
							"notes":       fiber.Map{"type": "string", "nullable": true},
							"absentCount": fiber.Map{"type": "integer"},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Jurnal diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("topic wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"404": errResp("Jurnal tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus jurnal mengajar",
					"description": "Membutuhkan sesi Bearer JWT aktif (hanya pemilik jurnal).",
					"responses": fiber.Map{
						"200": okResp("Jurnal dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"404": errResp("Jurnal tidak ditemukan"),
					},
				},
			},
			"/api/v1/teacher/teaching-documents": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar perangkat ajar milik guru",
					"description": "Scoped ketat ke `teacher_id = p.ID`. Menampilkan status verifikasi (`SUBMITTED`/`APPROVED`/`REJECTED`).",
					"parameters": []fiber.Map{
						queryParam("status", "string", "Filter status (SUBMITTED/APPROVED/REJECTED)", false),
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar perangkat ajar guru", envelopeSchema(arrayRefSchema("TeacherTeachingDoc"), false)),
						"400": errResp("Filter status atau semester tidak valid"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Submit perangkat ajar guru",
					"description": "Membutuhkan sesi Bearer JWT aktif (role `TEACHER`).",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"subjectId", "title", "fileKey"},
						"properties": fiber.Map{
							"subjectId":    fiber.Map{"type": "string"},
							"gradeLevel":   fiber.Map{"type": "integer"},
							"academicYear": fiber.Map{"type": "string"},
							"semester":     fiber.Map{"type": "integer"},
							"docType":      fiber.Map{"type": "string", "example": "MODUL_AJAR"},
							"title":        fiber.Map{"type": "string"},
							"fileKey":      fiber.Map{"type": "string"},
						},
					}),
					"responses": fiber.Map{
						"201": okResp("Perangkat ajar disubmit", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("subjectId, title, dan fileKey wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/teacher/teaching-documents/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit/revisi perangkat ajar guru",
					"description": "Hanya pemilik dokumen (`teacher_id = p.ID`). Ditolak bila status sudah `APPROVED` (`400`). Bila sebelumnya `REJECTED`, status direset ke `SUBMITTED`.",
					"requestBody": jsonBody(refSchema("TeacherTeachingDocUpdateInput")),
					"responses": fiber.Map{
						"200": okResp("Perangkat ajar direvisi", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Dokumen sudah APPROVED atau input tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"404": errResp("Perangkat ajar tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus perangkat ajar guru",
					"description": "Hanya pemilik dokumen (`teacher_id = p.ID`) dan ditolak bila status sudah `APPROVED` (`400`).",
					"responses": fiber.Map{
						"200": okResp("Perangkat ajar dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Dokumen sudah APPROVED"),
						"401": errResp("Tidak terautentikasi"),
						"404": errResp("Perangkat ajar tidak ditemukan"),
					},
				},
			},
			"/api/v1/teacher/attendances": fiber.Map{
				"get": fiber.Map{
					"summary":     "Riwayat presensi kelas yang diampu guru",
					"description": "Memerlukan permission `attendance.write` dan terverifikasi mengajar di `classId` (kecuali `class.all`/`*`).",
					"parameters": []fiber.Map{
						queryParam("classId", "string", "ID kelas (wajib)", true),
						queryParam("date", "string", "Tanggal presensi YYYY-MM-DD (wajib)", true),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar presensi kelas", envelopeSchema(arrayRefSchema("ClassAttendanceEntry"), false)),
						"400": errResp("classId dan date (YYYY-MM-DD) wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CLASS_ACCESS atau tanpa izin attendance.write"),
					},
				},
				"post": fiber.Map{
					"summary":     "Input presensi mapel oleh guru",
					"description": "Memerlukan permission RBAC `attendance.write`.",
					"requestBody": jsonBody(refSchema("AttendanceInput")),
					"responses": fiber.Map{
						"200": okResp("Presensi tersimpan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"message": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("studentProfileId, date, dan status wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission attendance.write"),
					},
				},
			},
			"/api/v1/teacher/attendances/batch": fiber.Map{
				"post": fiber.Map{
					"summary":     "Input/upsert presensi satu kelas sekaligus (batch)",
					"description": "Memerlukan permission `attendance.write`, maksimal 60 siswa per batch dalam 1 transaksi DB, dan terverifikasi mengajar di `classId` (kecuali `class.all`/`*`).",
					"requestBody": jsonBody(refSchema("BatchAttendanceRequest")),
					"responses": fiber.Map{
						"200": okResp("Presensi batch tersimpan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"classId": fiber.Map{"type": "string"}, "date": fiber.Map{"type": "string"}, "saved": fiber.Map{"type": "integer"}}}, false)),
						"400": errResp("Ukuran batch > 60, status tidak valid, atau payload kurang lengkap"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CLASS_ACCESS atau tanpa izin attendance.write"),
					},
				},
			},
			"/api/v1/teacher/exam-grades": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar nilai ujian pada kelas & mapel yang diampu guru",
					"description": "Diverifikasi terhadap jadwal mengajar guru (kecuali pemilik `curriculum.manage`/`*`).",
					"parameters": []fiber.Map{
						queryParam("classId", "string", "Filter ID kelas", false),
						queryParam("subjectId", "string", "Filter ID mata pelajaran", false),
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
						queryParam("examType", "string", "PTS/UTS/PAS/PAT/UAS/TUGAS", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar nilai ujian guru", envelopeSchema(arrayRefSchema("TeacherExamGradeRecord"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki jadwal mengajar pada kelas & mapel tersebut"),
					},
				},
				"post": fiber.Map{
					"summary":     "Input/upsert nilai ujian satuan atau batch oleh guru",
					"description": "Skor wajib 0–100, semester 1/2, examType valid, dan diverifikasi terhadap jadwal mengajar guru.",
					"requestBody": jsonBody(refSchema("ExamGradeRow")),
					"responses": fiber.Map{
						"201": okResp("Nilai ujian tersimpan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"inserted": fiber.Map{"type": "integer"}}}, false)),
						"400": errResp("Validasi skor/semester/examType gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak berwenang menginput nilai kelas & mapel ini"),
					},
				},
			},
			"/api/v1/teacher/exam-grades/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Koreksi nilai & catatan ujian oleh guru",
					"description": "Diverifikasi terhadap jadwal mengajar guru (kecuali pemilik `curriculum.manage`/`*`).",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"score"}, "properties": fiber.Map{"score": fiber.Map{"type": "number", "minimum": 0, "maximum": 100}, "notes": fiber.Map{"type": "string", "nullable": true}}}),
					"responses": fiber.Map{
						"200": okResp("Nilai ujian diperbarui", envelopeSchema(refSchema("TeacherExamGradeRecord"), false)),
						"400": errResp("Skor harus 0–100"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak berwenang mengoreksi nilai ini"),
						"404": errResp("Data nilai ujian tidak ditemukan"),
					},
				},
			},
			"/api/v1/teacher/discipline-points": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar poin kedisiplinan yang diinput guru",
					"description": "Scoped ketat ke `recorded_by = p.ID`. Mendukung filter `studentProfileId` dan `pointType`.",
					"parameters": []fiber.Map{
						queryParam("studentProfileId", "string", "Filter ID profil siswa", false),
						queryParam("pointType", "string", "Filter tipe poin (VIOLATION/MERIT)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar poin kedisiplinan guru", envelopeSchema(arrayRefSchema("DisciplinePoint"), false)),
						"400": errResp("Parameter pointType tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"500": errResp("Kesalahan server"),
					},
				},
				"post": fiber.Map{
					"summary":     "Catat poin pelanggaran atau apresiasi siswa oleh guru",
					"description": "Menyimpan `recorded_by = p.ID`. Wajib `studentProfileId`, `category`, `occurredOn` (`YYYY-MM-DD`), `pointType` (`VIOLATION`/`MERIT`), dan `points > 0`.",
					"requestBody": jsonBody(refSchema("DisciplinePoint")),
					"responses": fiber.Map{
						"201": okResp("Poin kedisiplinan tersimpan", envelopeSchema(refSchema("DisciplinePoint"), false)),
						"400": errResp("Input poin kedisiplinan tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"500": errResp("Kesalahan server"),
					},
				},
			},
			"/api/v1/teacher/counseling-referrals": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar rujukan BK yang dikirim guru",
					"description": "Scoped ketat ke `referred_by = p.ID`. **Privasi ketat:** tidak pernah mengekspos isi `counseling_logs`.",
					"responses": fiber.Map{
						"200": okResp("Daftar rujukan BK guru", envelopeSchema(arrayRefSchema("CounselingReferral"), false)),
						"401": errResp("Tidak terautentikasi"),
						"500": errResp("Kesalahan server"),
					},
				},
				"post": fiber.Map{
					"summary":     "Kirim rujukan siswa ke BK oleh guru",
					"description": "Menyimpan `referred_by = p.ID` dengan status awal `OPEN` dan default `urgency: MEDIUM`.",
					"requestBody": jsonBody(refSchema("TeacherCounselingReferralInput")),
					"responses": fiber.Map{
						"201": okResp("Rujukan BK tersimpan", envelopeSchema(refSchema("CounselingReferral"), false)),
						"400": errResp("studentProfileId dan reason wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"500": errResp("Kesalahan server"),
					},
				},
			},

			// Homeroom (Wali Kelas - Scoped)
			"/api/v1/homeroom/students": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar siswa rombel sesuai scopeClassId",
					"description": "Dibatasi pada `scopeClassId` milik `HOMEROOM_TEACHER` (atau `classId` bila memiliki `class.all`/`*`).",
					"parameters":  []fiber.Map{queryParam("classId", "string", "Filter ID kelas (opsional untuk pemilik izin class.all)", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar siswa rombel", envelopeSchema(arrayRefSchema("HomeroomStudent"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Akses dibatasi pada rombel Wali Kelas"),
					},
				},
			},
			"/api/v1/homeroom/leave-requests": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar pengajuan izin siswa rombel",
					"description": "Dibatasi pada `scopeClassId` milik `HOMEROOM_TEACHER`.",
					"parameters": []fiber.Map{
						queryParam("classId", "string", "Filter ID kelas", false),
						queryParam("status", "string", "Filter status izin", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar izin rombel", envelopeSchema(arrayRefSchema("LeaveRequest"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Akses dibatasi pada rombel Wali Kelas"),
					},
				},
			},
			"/api/v1/homeroom/leave-requests/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Review/setujui/tolak izin siswa rombel",
					"description": "Dibatasi pada `scopeClassId` milik `HOMEROOM_TEACHER`.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"status"}, "properties": fiber.Map{"status": fiber.Map{"type": "string", "enum": []string{"APPROVED", "REJECTED"}}}}),
					"responses": fiber.Map{
						"200": okResp("Status izin rombel diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Status harus APPROVED atau REJECTED"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Akses dibatasi pada rombel Wali Kelas"),
						"404": errResp("Pengajuan izin tidak ditemukan pada rombel"),
					},
				},
			},
			"/api/v1/homeroom/attendances/summary": fiber.Map{
				"get": fiber.Map{
					"summary":     "Rekap presensi rombel Wali Kelas",
					"description": "Dibatasi pada `scopeClassId` milik `HOMEROOM_TEACHER` (`403 FORBIDDEN_CLASS_SCOPE` untuk kelas lain).",
					"parameters": []fiber.Map{
						queryParam("classId", "string", "Filter ID kelas", false),
						queryParam("date", "string", "Tanggal (YYYY-MM-DD)", false),
						queryParam("year", "integer", "Tahun", false),
						queryParam("month", "integer", "Bulan (1–12)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Rekap presensi rombel", envelopeSchema(refSchema("AttendanceSummary"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CLASS_SCOPE"),
					},
				},
			},
			"/api/v1/homeroom/discipline-points": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar poin kedisiplinan siswa rombel",
					"description": "Dibatasi pada `scopeClassId` milik `HOMEROOM_TEACHER`.",
					"parameters":  []fiber.Map{queryParam("classId", "string", "Filter ID kelas", false)},
					"responses": fiber.Map{
						"200": okResp("Poin kedisiplinan rombel", envelopeSchema(arrayRefSchema("DisciplinePoint"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CLASS_SCOPE"),
					},
				},
			},
			"/api/v1/homeroom/report-cards/{id}/notes": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Simpan/update catatan wali kelas pada e-Rapor",
					"description": "Dibatasi pada `scopeClassId` milik `HOMEROOM_TEACHER`.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"notes"}, "properties": fiber.Map{"notes": fiber.Map{"type": "string"}}}),
					"responses": fiber.Map{
						"200": okResp("Catatan wali kelas tersimpan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CLASS_SCOPE"),
						"404": errResp("e-Rapor tidak ditemukan pada rombel"),
					},
				},
			},

			// Student (Siswa)
			"/api/v1/student/profile": fiber.Map{
				"get": fiber.Map{
					"summary":     "Profil & info rombel siswa",
					"description": "Data otomatis dibatasi ke profil siswa yang login (`student_profiles.user_id = p.ID`, anti-IDOR). Menampilkan NIS, NISN, nama lengkap, gender, rombel aktif, tahun ajaran, dan kontak wali kelas.",
					"responses": fiber.Map{
						"200": okResp("Profil siswa", envelopeSchema(refSchema("StudentProfile"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"404": errResp("Profil siswa tidak ditemukan atau belum tertaut"),
					},
				},
			},
			"/api/v1/student/schedules": fiber.Map{
				"get": fiber.Map{
					"summary":     "Jadwal pelajaran mingguan siswa",
					"description": "Data otomatis dibatasi ke rombel profil siswa yang login (`student_profiles.user_id = p.ID`, anti-IDOR).",
					"parameters": []fiber.Map{
						queryParam("dayOfWeek", "integer", "Filter hari (1=Senin s.d. 7=Minggu)", false),
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Jadwal pelajaran siswa", envelopeSchema(arrayRefSchema("ScheduleItem"), false)),
						"400": errResp("Parameter dayOfWeek atau semester tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"404": errResp("Profil siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/student/overview": fiber.Map{
				"get": fiber.Map{
					"summary":     "Overview harian siswa",
					"description": "Data otomatis dibatasi ke profil siswa yang login (`student_profiles.user_id = p.ID`). Jadwal hari ini, presensi hari ini, poin pelanggaran dan prestasi.",
					"responses": fiber.Map{
						"200": okResp("Ringkasan harian siswa", envelopeSchema(refSchema("StudentOverview"), false)),
						"401": errResp("Tidak terautentikasi"),
						"404": errResp("Ringkasan profil siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/student/report-cards": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar e-Rapor pribadi siswa",
					"description": "Data otomatis dibatasi ke profil siswa yang login (`student_profiles.user_id = p.ID`). Hanya menampilkan e-Rapor berstatus `is_published = true`.",
					"responses": fiber.Map{
						"200": okResp("Daftar e-Rapor siswa", envelopeSchema(arrayRefSchema("ReportCardItem"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/student/attendances": fiber.Map{
				"get": fiber.Map{
					"summary":     "Riwayat presensi pribadi siswa",
					"description": "Data otomatis dibatasi ke profil siswa yang login (`student_profiles.user_id = p.ID`, anti-IDOR). Default bulan/tahun berjalan beserta ringkasan `meta.summary` (`present`, `late`, `sick`, `permission`, `absent`).",
					"parameters": []fiber.Map{
						queryParam("year", "integer", "Filter tahun (default tahun berjalan)", false),
						queryParam("month", "integer", "Filter bulan 1–12 (default bulan berjalan)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Riwayat presensi siswa", envelopeSchema(arrayRefSchema("AttendanceEntry"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"404": errResp("Profil siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/student/grades": fiber.Map{
				"get": fiber.Map{
					"summary":     "Rincian nilai ujian pribadi siswa",
					"description": "Data otomatis dibatasi ke profil siswa yang login (`student_profiles.user_id = p.ID`, anti-IDOR).",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
						queryParam("examType", "string", "PTS/UTS/PAS/PAT/UAS/TUGAS", false),
					},
					"responses": fiber.Map{
						"200": okResp("Nilai ujian siswa", envelopeSchema(arrayRefSchema("ExamGradeRow"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"404": errResp("Profil siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/student/discipline-points": fiber.Map{
				"get": fiber.Map{
					"summary":     "Riwayat poin kedisiplinan siswa",
					"description": "Data otomatis dibatasi ke profil siswa yang login (`student_profiles.user_id = p.ID`, anti-IDOR). Menampilkan poin `VIOLATION` dan `MERIT` beserta akumulasi total pada `meta`. Tidak pernah mengekspos `counseling_logs`.",
					"responses": fiber.Map{
						"200": okResp("Poin kedisiplinan siswa", envelopeSchema(arrayRefSchema("DisciplinePoint"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"404": errResp("Profil siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/student/achievements": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar prestasi & lomba siswa",
					"description": "Data otomatis dibatasi ke profil siswa yang login (`student_profiles.user_id = p.ID`, anti-IDOR).",
					"responses": fiber.Map{
						"200": okResp("Daftar prestasi siswa", envelopeSchema(arrayRefSchema("StudentAchievement"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"404": errResp("Profil siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/student/extracurriculars": fiber.Map{
				"get": fiber.Map{
					"summary":     "Ekstrakurikuler yang diikuti siswa",
					"description": "Data otomatis dibatasi ke profil siswa yang login (`student_profiles.user_id = p.ID`, anti-IDOR). Menampilkan nama ekskul, jadwal, tahun ajaran, dan peran (`role`).",
					"responses": fiber.Map{
						"200": okResp("Daftar ekstrakurikuler siswa", envelopeSchema(arrayRefSchema("ChildExtracurricular"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"404": errResp("Profil siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/student/extracurriculars/available": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar ekstrakurikuler aktif yang tersedia",
					"description": "Data otomatis dibatasi ke profil siswa yang login (`student_profiles.user_id = p.ID`). Menampilkan ekstrakurikuler `is_active = true` beserta jadwal dan flag `isJoined`.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran (default tahun ajaran aktif)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar ekstrakurikuler tersedia", envelopeSchema(arrayRefSchema("AvailableExtracurricular"), false)),
						"401": errResp("Tidak terautentikasi"),
						"404": errResp("Profil siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/student/extracurriculars/register": fiber.Map{
				"post": fiber.Map{
					"summary":     "Daftar mandiri ke ekstrakurikuler",
					"description": "Siswa mendaftar mandiri dengan `role = MEMBER`. Dibatasi maksimal 2 ekstrakurikuler aktif per tahun ajaran, menolak ekskul nonaktif (`400`), dan mencegah duplikasi (`409`).",
					"requestBody": jsonBody(refSchema("StudentExtracurricularRegisterInput")),
					"responses": fiber.Map{
						"201": okResp("Berhasil mendaftar ekstrakurikuler", envelopeSchema(refSchema("ChildExtracurricular"), false)),
						"400": errResp("Ekskul nonaktif, input tidak valid, atau batas maksimal tercapai"),
						"401": errResp("Tidak terautentikasi"),
						"404": errResp("Profil siswa atau ekstrakurikuler tidak ditemukan"),
						"409": errResp("Sudah terdaftar pada ekstrakurikuler ini"),
					},
				},
			},
			"/api/v1/student/extracurriculars/{id}/unregister": fiber.Map{
				"delete": fiber.Map{
					"summary":     "Batalkan keanggotaan ekstrakurikuler",
					"description": "Menghapus keanggotaan siswa yang login (`student_profiles.user_id = p.ID`) dari ekstrakurikuler `{id}` pada tahun ajaran terkait.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Tahun ajaran terkait (opsional)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Keanggotaan dibatalkan", envelopeSchema(refSchema("StudentExtracurricularUnregisterResult"), false)),
						"401": errResp("Tidak terautentikasi"),
						"404": errResp("Profil siswa atau keanggotaan tidak ditemukan"),
					},
				},
			},
			"/api/v1/student/leave-requests": fiber.Map{
				"get": fiber.Map{
					"summary":     "Riwayat pengajuan izin untuk siswa",
					"description": "Data otomatis dibatasi ke profil siswa yang login (`student_profiles.user_id = p.ID`, anti-IDOR). Menampilkan status pengajuan izin dari orang tua (`PENDING`/`APPROVED`/`REJECTED`).",
					"parameters": []fiber.Map{
						queryParam("status", "string", "Filter status izin (PENDING/APPROVED/REJECTED)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Riwayat pengajuan izin siswa", envelopeSchema(arrayRefSchema("LeaveRequest"), false)),
						"400": errResp("Parameter status tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"404": errResp("Profil siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/student/library-loans": fiber.Map{
				"get": fiber.Map{
					"summary":     "Peminjaman buku perpustakaan pribadi siswa",
					"description": "Dilayani oleh `ops-service`. Data otomatis dibatasi ke akun yang login (`borrower_user_id = p.ID`, anti-IDOR). Menampilkan buku `BORROWED`/`RETURNED` beserta `dueAt`, `returnedAt`, dan `fineAmount`.",
					"parameters": append(
						[]fiber.Map{queryParam("status", "string", "Filter status (BORROWED/RETURNED)", false)},
						paginationParams()...,
					),
					"responses": fiber.Map{
						"200": okResp("Daftar peminjaman buku pribadi", envelopeSchema(arrayRefSchema("LibraryLoan"), true)),
						"400": errResp("Parameter status tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"404": errResp("Data tidak ditemukan"),
					},
				},
			},

			// Parent (Orang Tua)
			"/api/v1/parent/children": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar anak terverifikasi",
					"description": "Menampilkan anak yang tertaut pada `parent_student_links` milik akun `PARENT` aktif.",
					"responses": fiber.Map{
						"200": okResp("Daftar anak tertaut", envelopeSchema(arrayRefSchema("ChildSummary"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/parent/children/{studentId}/profile": fiber.Map{
				"get": fiber.Map{
					"summary":     "Profil anak & kontak wali kelas",
					"description": "Menampilkan data induk anak (NIS, NISN, kelas, tahun ajaran) beserta nama & email wali kelas. Diverifikasi via `IsParentOfStudent` (`403 FORBIDDEN_CHILD_ACCESS` jika bukan anak tertaut).",
					"responses": fiber.Map{
						"200": okResp("Profil anak dan wali kelas", envelopeSchema(refSchema("ChildProfile"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CHILD_ACCESS"),
						"404": errResp("Profil anak tidak ditemukan"),
					},
				},
			},
			"/api/v1/parent/children/{studentId}/overview": fiber.Map{
				"get": fiber.Map{
					"summary":     "Overview nilai, presensi & poin anak",
					"description": "Diverifikasi terhadap `parent_student_links` milik akun `PARENT` aktif.",
					"responses": fiber.Map{
						"200": okResp("Ringkasan harian anak", envelopeSchema(refSchema("StudentOverview"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki akses ke data siswa ini"),
					},
				},
			},
			"/api/v1/parent/leave-requests": fiber.Map{
				"get": fiber.Map{
					"summary":     "Riwayat pengajuan izin oleh orang tua",
					"description": "Menampilkan seluruh pengajuan izin yang dibuat akun `PARENT` aktif.",
					"parameters": []fiber.Map{
						queryParam("studentId", "string", "Filter berdasarkan ID profil siswa anak", false),
						queryParam("status", "string", "Filter status izin (PENDING/APPROVED/REJECTED)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Riwayat pengajuan izin", envelopeSchema(arrayRefSchema("LeaveRequest"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Ajukan izin online untuk anak",
					"description": "Diverifikasi terhadap `parent_student_links` milik akun `PARENT` aktif. Mendukung lampiran opsional `attachmentFileKey` (mis. hasil upload surat dokter ke `/api/v1/files/upload`).",
					"requestBody": jsonBody(refSchema("CreateLeaveRequestInput")),
					"responses": fiber.Map{
						"201": okResp("Pengajuan izin tersimpan", envelopeSchema(refSchema("LeaveRequest"), false)),
						"400": errResp("Data pengajuan izin wajib diisi lengkap"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Hanya dapat mengajukan izin untuk anak yang tertaut"),
					},
				},
			},
			"/api/v1/parent/children/{studentId}/report-cards": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar e-Rapor anak yang sudah terbit",
					"description": "Menampilkan e-Rapor berstatus `is_published = true`. Diverifikasi via `IsParentOfStudent` (`403 FORBIDDEN_CHILD_ACCESS` jika bukan anak tertaut).",
					"responses": fiber.Map{
						"200": okResp("Daftar e-Rapor anak", envelopeSchema(arrayRefSchema("ReportCardItem"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CHILD_ACCESS"),
						"404": errResp("Data anak tidak ditemukan"),
					},
				},
			},
			"/api/v1/parent/children/{studentId}/attendances": fiber.Map{
				"get": fiber.Map{
					"summary":     "Riwayat presensi anak",
					"description": "Diverifikasi via `IsParentOfStudent`.",
					"parameters": []fiber.Map{
						queryParam("year", "integer", "Filter tahun", false),
						queryParam("month", "integer", "Filter bulan (1–12)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Riwayat presensi anak", envelopeSchema(arrayRefSchema("AttendanceEntry"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CHILD_ACCESS"),
						"404": errResp("Data anak tidak ditemukan"),
					},
				},
			},
			"/api/v1/parent/children/{studentId}/grades": fiber.Map{
				"get": fiber.Map{
					"summary":     "Rincian nilai ujian anak",
					"description": "Diverifikasi via `IsParentOfStudent`.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
						queryParam("examType", "string", "PTS/UTS/PAS/PAT/UAS/TUGAS", false),
					},
					"responses": fiber.Map{
						"200": okResp("Nilai ujian anak", envelopeSchema(arrayRefSchema("ExamGradeRow"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CHILD_ACCESS"),
						"404": errResp("Data anak tidak ditemukan"),
					},
				},
			},
			"/api/v1/parent/children/{studentId}/discipline-points": fiber.Map{
				"get": fiber.Map{
					"summary":     "Poin pelanggaran & apresiasi anak",
					"description": "Menampilkan daftar poin `VIOLATION` dan `MERIT` anak beserta akumulasi total pada `meta`. Diverifikasi via `IsParentOfStudent`.",
					"responses": fiber.Map{
						"200": okResp("Poin kedisiplinan anak", envelopeSchema(arrayRefSchema("DisciplinePoint"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CHILD_ACCESS"),
						"404": errResp("Data anak tidak ditemukan"),
					},
				},
			},
			"/api/v1/parent/children/{studentId}/achievements": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar prestasi & lomba anak",
					"description": "Diverifikasi via `IsParentOfStudent`.",
					"responses": fiber.Map{
						"200": okResp("Daftar prestasi anak", envelopeSchema(arrayRefSchema("StudentAchievement"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CHILD_ACCESS"),
						"404": errResp("Data anak tidak ditemukan"),
					},
				},
			},
			"/api/v1/parent/children/{studentId}/extracurriculars": fiber.Map{
				"get": fiber.Map{
					"summary":     "Ekstrakurikuler yang diikuti anak",
					"description": "Menampilkan ekstrakurikuler anak beserta jadwal dan peran (`role`). Diverifikasi via `IsParentOfStudent`.",
					"responses": fiber.Map{
						"200": okResp("Daftar ekstrakurikuler anak", envelopeSchema(arrayRefSchema("ChildExtracurricular"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CHILD_ACCESS"),
						"404": errResp("Data anak tidak ditemukan"),
					},
				},
			},
			"/api/v1/parent/children/{studentId}/ews": fiber.Map{
				"get": fiber.Map{
					"summary":     "Status peringatan dini (EWS) anak",
					"description": "Menampilkan `riskLevel`, `absentDays30d`, `violationPoints`, dan daftar rujukan (`counseling_referrals`). **Privasi ketat:** tidak pernah mengekspos isi `counseling_logs`.",
					"responses": fiber.Map{
						"200": okResp("Status EWS ringkas anak", envelopeSchema(refSchema("ChildEWSStatus"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CHILD_ACCESS"),
						"404": errResp("Data anak tidak ditemukan"),
					},
				},
			},
			"/api/v1/parent/children/{studentId}/library-loans": fiber.Map{
				"get": fiber.Map{
					"summary":     "Sirkulasi peminjaman buku perpustakaan anak",
					"description": "Dilayani oleh `ops-service`. Menampilkan buku yang sedang dipinjam (`BORROWED`), riwayat pengembalian, jatuh tempo (`dueAt`), dan denda (`fineAmount`). Diverifikasi via `parent_student_links`.",
					"parameters": paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar peminjaman buku anak", envelopeSchema(arrayRefSchema("LibraryLoan"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("FORBIDDEN_CHILD_ACCESS"),
						"404": errResp("Data anak tidak ditemukan"),
					},
				},
			},

			// Reports
			"/api/v1/reports/attendance/monthly": fiber.Map{
				"get": fiber.Map{
					"summary":     "Laporan presensi bulanan (JSON/CSV)",
					"description": "Gunakan `format=csv` untuk mengunduh attachment CSV.",
					"parameters": []fiber.Map{
						queryParam("year", "integer", "Tahun laporan (2000-2100)", false),
						queryParam("month", "integer", "Bulan laporan (1-12)", false),
						queryParam("classId", "string", "Filter berdasarkan ID kelas", false),
						queryParam("format", "string", "Format output: json (default) atau csv", false),
					},
					"responses": fiber.Map{
						"200": csvOrJsonResp("Laporan presensi bulanan (JSON atau CSV)", envelopeSchema(arrayRefSchema("AttendanceReportRow"), false)),
						"400": errResp("Parameter year/month tidak valid"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/reports/attendance/semester": fiber.Map{
				"get": fiber.Map{
					"summary":     "Laporan presensi semester (JSON/CSV)",
					"description": "Gunakan `format=csv` untuk mengunduh attachment CSV.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Tahun ajaran format YYYY/YYYY (mis. 2026/2027)", true),
						queryParam("semester", "integer", "Semester (1 atau 2)", false),
						queryParam("classId", "string", "Filter berdasarkan ID kelas", false),
						queryParam("format", "string", "Format output: json (default) atau csv", false),
					},
					"responses": fiber.Map{
						"200": csvOrJsonResp("Laporan presensi semester (JSON atau CSV)", envelopeSchema(arrayRefSchema("AttendanceReportRow"), false)),
						"400": errResp("Parameter academicYear atau semester tidak valid"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/reports/grades": fiber.Map{
				"get": fiber.Map{
					"summary":     "Laporan nilai ujian PTS/UTS/PAS/PAT/UAS (JSON/CSV)",
					"description": "Gunakan `format=csv` untuk mengunduh attachment CSV.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("semester", "integer", "Filter semester (1 atau 2)", false),
						queryParam("examType", "string", "Filter jenis ujian (PTS/UTS/PAS/PAT/UAS/TUGAS)", false),
						queryParam("classId", "string", "Filter berdasarkan ID kelas", false),
						queryParam("format", "string", "Format output: json (default) atau csv", false),
					},
					"responses": fiber.Map{
						"200": csvOrJsonResp("Laporan nilai ujian (JSON atau CSV)", envelopeSchema(arrayRefSchema("ExamGradeRow"), false)),
						"400": errResp("Parameter semester atau examType tidak valid"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},

			// Moodle Bridge (Redis SWR)
			"/api/v1/moodle-bridge/courses": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar kursus Moodle (Redis SWR)",
					"description": "Proxy ke REST API Moodle dengan cache Redis stale-while-revalidate (5–15 menit).",
					"responses": fiber.Map{
						"200": okResp("Daftar kursus dari Moodle", moodleCacheEnvelope()),
						"401": errResp("Tidak terautentikasi"),
						"502": errResp("Layanan LMS Moodle sedang tidak tersedia"),
					},
				},
			},
			"/api/v1/moodle-bridge/assignments": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar tugas Moodle (Redis SWR)",
					"description": "Proxy ke REST API Moodle dengan cache Redis stale-while-revalidate (5–15 menit).",
					"responses": fiber.Map{
						"200": okResp("Daftar tugas dari Moodle", moodleCacheEnvelope()),
						"401": errResp("Tidak terautentikasi"),
						"502": errResp("Layanan LMS Moodle sedang tidak tersedia"),
					},
				},
			},
			"/api/v1/moodle-bridge/grades": fiber.Map{
				"get": fiber.Map{
					"summary":     "Ringkasan nilai Moodle (Redis SWR)",
					"description": "Proxy ke REST API Moodle dengan cache Redis stale-while-revalidate (5–15 menit).",
					"responses": fiber.Map{
						"200": okResp("Ringkasan nilai dari Moodle", moodleCacheEnvelope()),
						"401": errResp("Tidak terautentikasi"),
						"502": errResp("Ringkasan nilai LMS Moodle sedang tidak tersedia"),
					},
				},
			},
			"/api/v1/moodle-bridge/summary": fiber.Map{
				"get": fiber.Map{
					"summary":     "Ringkasan gabungan LMS/CBT Moodle (Redis SWR)",
					"description": "Proxy ke REST API Moodle dengan cache Redis stale-while-revalidate (5–15 menit).",
					"responses": fiber.Map{
						"200": okResp("Ringkasan gabungan LMS Moodle", envelopeSchema(fiber.Map{"type": "object", "additionalProperties": true}, false)),
						"401": errResp("Tidak terautentikasi"),
						"502": errResp("Ringkasan LMS Moodle sedang tidak tersedia"),
					},
				},
			},

			// Public (Tanpa Auth)
			"/api/v1/public/home": fiber.Map{
				"get": fiber.Map{
					"summary":     "Beranda publik CMS (Redis cache)",
					"description": "Endpoint publik tanpa autentikasi (cache Redis TTL 120 detik).",
					"responses": fiber.Map{
						"200": okResp("Data beranda publik CMS", fiber.Map{
							"type":     "object",
							"required": []string{"success", "data", "meta"},
							"properties": fiber.Map{
								"success": fiber.Map{"type": "boolean", "example": true},
								"data":    refSchema("PublicHome"),
								"meta": fiber.Map{
									"type":     "object",
									"required": []string{"cache"},
									"properties": fiber.Map{
										"cache": fiber.Map{"type": "string", "enum": []string{"hit", "miss"}},
									},
								},
							},
						}),
						"500": errResp("Gagal memuat data beranda sekolah"),
					},
				},
			},
			"/api/v1/public/articles": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar artikel berita publik",
					"description": "Endpoint publik tanpa autentikasi (cache Redis pada halaman 1 tanpa filter).",
					"parameters":  append(paginationParams(), queryParam("category", "string", "Filter kategori artikel", false)),
					"responses": fiber.Map{
						"200": okResp("Daftar artikel publik berpaginasi", envelopeSchema(arrayRefSchema("ArticleSummary"), true)),
						"500": errResp("Gagal memuat daftar berita"),
					},
				},
			},
			"/api/v1/public/articles/{slug}": fiber.Map{
				"get": fiber.Map{
					"summary":     "Detail artikel berita publik",
					"description": "Endpoint publik tanpa autentikasi.",
					"responses": fiber.Map{
						"200": okResp("Detail artikel", envelopeSchema(refSchema("ArticleDetail"), false)),
						"404": errResp("Artikel tidak ditemukan"),
					},
				},
			},
			"/api/v1/public/announcements": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar pengumuman publik",
					"description": "Endpoint publik tanpa autentikasi.",
					"parameters":  paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar pengumuman berpaginasi", envelopeSchema(arrayRefSchema("Announcement"), true)),
						"500": errResp("Gagal memuat pengumuman publik"),
					},
				},
			},
			"/api/v1/public/ppdb": fiber.Map{
				"get": fiber.Map{
					"summary":     "Informasi publik PPDB",
					"description": "Endpoint publik tanpa autentikasi.",
					"responses": fiber.Map{
						"200": okResp("Ringkasan informasi PPDB", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"title": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}, "url": fiber.Map{"type": "string"}}}, false)),
					},
				},
			},
			"/api/v1/public/feedback": fiber.Map{
				"post": fiber.Map{
					"summary":     "Kirim pengaduan publik (rate limited)",
					"description": "Endpoint publik tanpa autentikasi. Dibatasi rate limit 5 permintaan / 10 menit per IP.",
					"requestBody": jsonBody(refSchema("PublicFeedbackInput")),
					"responses": fiber.Map{
						"201": okResp("Pengaduan tersimpan", envelopeSchema(refSchema("PublicFeedbackRecord"), false)),
						"400": errResp("Validasi input gagal atau panjang melebihi batas"),
						"429": errResp("Batas pengiriman pengaduan tercapai (rate limited)"),
						"500": errResp("Gagal menyimpan pengaduan publik"),
					},
				},
			},
			"/api/v1/public/letters/verify/{qrToken}": fiber.Map{
				"get": fiber.Map{
					"summary":     "Verifikasi keaslian E-Persuratan via token QR",
					"description": "Endpoint publik tanpa autentikasi untuk memvalidasi keaslian surat keluar sekolah.",
					"responses": fiber.Map{
						"200": okResp("Hasil verifikasi surat", envelopeSchema(refSchema("LetterVerification"), false)),
						"404": errResp("Dokumen surat tidak ditemukan atau kode QR tidak valid"),
					},
				},
			},
			"/api/v1/public/calendar": fiber.Map{
				"get": fiber.Map{
					"summary":     "Kalender akademik & hari libur publik (cache Redis 5 menit)",
					"description": "Endpoint publik tanpa autentikasi untuk portal web sekolah.",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran", false),
						queryParam("year", "integer", "Filter tahun (2000–2100)", false),
						queryParam("month", "integer", "Filter bulan (1–12)", false),
						queryParam("category", "string", "HOLIDAY/EXAM/SCHOOL_EVENT/REPORT_CARD", false),
					},
					"responses": fiber.Map{
						"200": okResp("Agenda kalender publik", envelopeSchema(arrayRefSchema("CalendarEvent"), false)),
						"400": errResp("Parameter year/month tidak valid"),
					},
				},
			},

			// Notifications
			// Finance (Bendahara Keuangan)
			"/api/v1/finance/overview": fiber.Map{
				"get": fiber.Map{
					"summary":     "Ringkasan dashboard keuangan sekolah",
					"description": "Memerlukan permission `finance.read` atau `finance.manage`.",
					"parameters":  []fiber.Map{queryParam("fiscalYear", "integer", "Tahun anggaran (default tahun berjalan)", false)},
					"responses": fiber.Map{
						"200": okResp("Ringkasan keuangan", envelopeSchema(refSchema("FinanceOverview"), false)),
						"400": errResp("Parameter fiscalYear tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.read atau finance.manage"),
					},
				},
			},
			"/api/v1/finance/budgets": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar pos anggaran RKAS",
					"description": "Memerlukan permission `finance.read` atau `finance.manage`. Menyertakan kalkulasi `realizedAmount` dan `remainingAmount`.",
					"parameters": []fiber.Map{
						queryParam("fiscalYear", "integer", "Filter tahun anggaran", false),
						queryParam("fundSource", "string", "Filter sumber dana (BOS/BOP/COMMITTEE/OTHER)", false),
						queryParam("status", "string", "Filter status (DRAFT/APPROVED/CLOSED)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar pos anggaran RKAS", envelopeSchema(arrayRefSchema("BudgetPlan"), false)),
						"400": errResp("Parameter fiscalYear tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.read atau finance.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah pos anggaran RKAS",
					"description": "Memerlukan permission `finance.manage`.",
					"requestBody": jsonBody(refSchema("BudgetPlanInput")),
					"responses": fiber.Map{
						"201": okResp("Pos anggaran tersimpan", envelopeSchema(refSchema("BudgetPlan"), false)),
						"400": errResp("Input pos anggaran tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.manage"),
					},
				},
			},
			"/api/v1/finance/budgets/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Perbarui pos anggaran RKAS",
					"description": "Memerlukan permission `finance.manage`.",
					"requestBody": jsonBody(refSchema("BudgetPlanUpdateInput")),
					"responses": fiber.Map{
						"200": okResp("Pos anggaran diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Input tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.manage"),
						"404": errResp("Pos anggaran tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus pos anggaran RKAS",
					"description": "Memerlukan permission `finance.manage`.",
					"responses": fiber.Map{
						"200": okResp("Pos anggaran dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.manage"),
						"404": errResp("Pos anggaran tidak ditemukan"),
					},
				},
			},
			"/api/v1/finance/transactions": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar transaksi Buku Kas Umum (BKU)",
					"description": "Memerlukan permission `finance.read` atau `finance.manage`.",
					"parameters": append(
						[]fiber.Map{
							queryParam("fiscalYear", "integer", "Filter tahun anggaran", false),
							queryParam("month", "integer", "Filter bulan (1–12)", false),
							queryParam("fundSource", "string", "Filter sumber dana (BOS/BOP/COMMITTEE/OTHER)", false),
							queryParam("transactionType", "string", "Filter tipe (INCOME/EXPENSE)", false),
						},
						paginationParams()...,
					),
					"responses": fiber.Map{
						"200": okResp("Daftar transaksi BKU berpaginasi", envelopeSchema(arrayRefSchema("CashTransaction"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.read atau finance.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Catat transaksi kas (INCOME/EXPENSE)",
					"description": "Memerlukan permission `finance.manage`. Mengembalikan `409 BUDGET_EXCEEDED` bila `EXPENSE` melebihi sisa pagu RKAS.",
					"requestBody": jsonBody(refSchema("CashTransactionInput")),
					"responses": fiber.Map{
						"201": okResp("Transaksi BKU tersimpan", envelopeSchema(refSchema("CashTransaction"), false)),
						"400": errResp("Input transaksi tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.manage"),
						"404": errResp("Pos anggaran RKAS tidak ditemukan"),
						"409": errResp("BUDGET_EXCEEDED"),
					},
				},
			},
			"/api/v1/finance/transactions/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Perbarui transaksi BKU",
					"description": "Memerlukan permission `finance.manage`.",
					"requestBody": jsonBody(refSchema("CashTransactionUpdateInput")),
					"responses": fiber.Map{
						"200": okResp("Transaksi BKU diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Format payload tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.manage"),
						"404": errResp("Transaksi tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus transaksi BKU",
					"description": "Memerlukan permission `finance.manage`.",
					"responses": fiber.Map{
						"200": okResp("Transaksi BKU dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.manage"),
						"404": errResp("Transaksi tidak ditemukan"),
					},
				},
			},
			"/api/v1/finance/disbursements": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar pengajuan & pencairan dana",
					"description": "`TREASURER` dan `PRINCIPAL` melihat seluruh pengajuan; pengusul lainnya hanya melihat pengajuannya sendiri.",
					"parameters":  []fiber.Map{queryParam("status", "string", "Filter status (PENDING/APPROVED/REJECTED/DISBURSED)", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar pengajuan dana", envelopeSchema(arrayRefSchema("DisbursementRequest"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Ajukan pencairan dana untuk pos RKAS",
					"description": "Setiap pengguna terautentikasi dapat mengajukan dana kegiatan dengan status awal `PENDING`.",
					"requestBody": jsonBody(refSchema("DisbursementRequestInput")),
					"responses": fiber.Map{
						"201": okResp("Pengajuan dana tersimpan", envelopeSchema(refSchema("DisbursementRequest"), false)),
						"400": errResp("Input pengajuan tidak valid"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/finance/disbursements/{id}/approve": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Setujui atau tolak pengajuan dana",
					"description": "Memerlukan permission `approvals.manage` (Kepala Sekolah).",
					"requestBody": jsonBody(refSchema("DisbursementApproveInput")),
					"responses": fiber.Map{
						"200": okResp("Keputusan persetujuan tersimpan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Status harus APPROVED atau REJECTED"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin approvals.manage"),
						"404": errResp("Pengajuan PENDING tidak ditemukan"),
					},
				},
			},
			"/api/v1/finance/disbursements/{id}/disburse": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Cairkan dana pengajuan APPROVED & catat ke BKU",
					"description": "Memerlukan permission `finance.manage` (Bendahara). Dalam 1 transaksi DB mengubah status ke `DISBURSED` dan otomatis mencatat `EXPENSE` di `cash_transactions`.",
					"responses": fiber.Map{
						"200": okResp("Dana dicairkan & tercatat di BKU", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}, "transaction": refSchema("CashTransaction")}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.manage"),
						"404": errResp("Pengajuan tidak ditemukan"),
						"409": errResp("Pengajuan belum APPROVED atau pagu RKAS terlampaui"),
					},
				},
			},
			"/api/v1/finance/budgets/import": fiber.Map{
				"post": fiber.Map{
					"summary":     "Bulk upsert pagu RKAS dari ARKAS/e-BOP",
					"description": "Memerlukan permission `finance.manage`. Menerima 1–1.000 baris.",
					"requestBody": jsonBody(refSchema("BudgetPlanImportInput")),
					"responses": fiber.Map{
						"200": okResp("Hasil import pagu RKAS", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"inserted": fiber.Map{"type": "integer"}, "failed": fiber.Map{"type": "integer"}, "errors": fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}}}}, false)),
						"400": errResp("Jumlah baris tidak valid atau field wajib kurang"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.manage"),
					},
				},
			},
			"/api/v1/finance/disbursements/{id}/spj": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar dokumen SPJ terlampir",
					"description": "Menampilkan dokumen Nota, Faktur Pajak, BAST, dan Foto pada pengajuan `{id}`.",
					"responses": fiber.Map{
						"200": okResp("Daftar dokumen SPJ", envelopeSchema(arrayRefSchema("SPJDocument"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Lampirkan dokumen SPJ lokal",
					"description": "Dapat dilakukan oleh pengusul (`requester_user_id = p.ID`) atau Bendahara (`finance.manage`).",
					"requestBody": jsonBody(refSchema("SPJDocumentInput")),
					"responses": fiber.Map{
						"201": okResp("Dokumen SPJ tersimpan", envelopeSchema(refSchema("SPJDocument"), false)),
						"400": errResp("docType, title, atau fileKey tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Hanya pengusul atau Bendahara yang diizinkan"),
						"404": errResp("Pengajuan dana tidak ditemukan"),
					},
				},
			},
			"/api/v1/finance/spj/{docId}": fiber.Map{
				"delete": fiber.Map{
					"summary":     "Hapus dokumen SPJ sebelum diverifikasi",
					"description": "Dapat dilakukan oleh uploader atau Bendahara (`finance.manage`) selama status pengajuan belum `SPJ_VERIFIED`.",
					"responses": fiber.Map{
						"200": okResp("Dokumen SPJ dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Dokumen sudah SPJ_VERIFIED"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Hanya uploader atau Bendahara yang diizinkan"),
						"404": errResp("Dokumen SPJ tidak ditemukan"),
					},
				},
			},
			"/api/v1/finance/disbursements/{id}/verify-spj": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Verifikasi kelengkapan berkas SPJ",
					"description": "Memerlukan permission `finance.manage`. Mengubah status menjadi `SPJ_VERIFIED` (minimal 1 dokumen SPJ wajib terlampir).",
					"responses": fiber.Map{
						"200": okResp("SPJ diverifikasi", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("SPJ_REQUIRED"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.manage"),
						"404": errResp("Pengajuan dana tidak ditemukan"),
						"409": errResp("Status pengajuan belum DISBURSED"),
					},
				},
			},
			"/api/v1/finance/reports/realization": fiber.Map{
				"get": fiber.Map{
					"summary":     "Laporan realisasi anggaran & kelengkapan SPJ (JSON/CSV)",
					"description": "Memerlukan permission `finance.read` atau `finance.manage`. Gunakan `format=csv` untuk ekspor CSV aman (`csvutil.Encode`).",
					"parameters": []fiber.Map{
						queryParam("fiscalYear", "integer", "Filter tahun anggaran", false),
						queryParam("fundSource", "string", "Filter sumber dana (BOS/BOP/COMMITTEE/OTHER)", false),
						queryParam("format", "string", "Format output: json (default) atau csv", false),
					},
					"responses": fiber.Map{
						"200": csvOrJsonResp("Laporan realisasi anggaran", envelopeSchema(arrayRefSchema("RealizationRow"), false)),
						"400": errResp("Filter fiscalYear tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.read atau finance.manage"),
					},
				},
			},
			"/api/v1/finance/reports/bku": fiber.Map{
				"get": fiber.Map{
					"summary":     "Laporan Buku Kas Umum (JSON/CSV)",
					"description": "Memerlukan permission `finance.read` atau `finance.manage`. Gunakan `format=csv` untuk mengunduh file CSV aman (`csvutil.Encode`).",
					"parameters": []fiber.Map{
						queryParam("fiscalYear", "integer", "Filter tahun anggaran", false),
						queryParam("month", "integer", "Filter bulan (1–12)", false),
						queryParam("fundSource", "string", "Filter sumber dana (BOS/BOP/COMMITTEE/OTHER)", false),
						queryParam("format", "string", "Format output: json (default) atau csv", false),
					},
					"responses": fiber.Map{
						"200": csvOrJsonResp("Laporan BKU dengan saldo berjalan", envelopeSchema(arrayRefSchema("BKURow"), false)),
						"400": errResp("Filter fiscalYear atau month tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin finance.read atau finance.manage"),
					},
				},
			},

			"/api/v1/notifications": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar notifikasi in-app milik user aktif",
					"description": "Scoped ke `p.ID`. Mengembalikan `unreadCount` pada `meta`.",
					"parameters":  append(paginationParams(), queryParam("unreadOnly", "boolean", "Hanya tampilkan yang belum dibaca", false)),
					"responses": fiber.Map{
						"200": okResp("Daftar notifikasi berpaginasi + unreadCount", envelopeSchema(arrayRefSchema("NotificationRecord"), true)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/notifications/read-all": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Tandai semua notifikasi user aktif sudah dibaca",
					"description": "Scoped ke `p.ID`.",
					"responses": fiber.Map{
						"200": okResp("Seluruh notifikasi ditandai dibaca", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"updated": fiber.Map{"type": "integer", "format": "int64"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/notifications/{id}/read": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Tandai satu notifikasi sudah dibaca",
					"description": "Wajib cek kepemilikan `user_id = p.ID`.",
					"responses": fiber.Map{
						"200": okResp("Notifikasi ditandai dibaca", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "isRead": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"404": errResp("Notifikasi tidak ditemukan atau bukan milik Anda"),
					},
				},
			},

			// CMS / Humas
			"/api/v1/cms/articles": fiber.Map{
				"post": fiber.Map{
					"summary":     "Buat artikel CMS",
					"description": "Memerlukan permission RBAC `cms.manage`. Otomatis menghapus cache publik CMS.",
					"requestBody": jsonBody(refSchema("CreateArticleInput")),
					"responses": fiber.Map{
						"201": okResp("Artikel dibuat", envelopeSchema(refSchema("ArticleDetail"), false)),
						"400": errResp("Slug, judul, dan konten artikel wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
					},
				},
			},
			"/api/v1/cms/articles/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit artikel CMS",
					"description": "Memerlukan permission RBAC `cms.manage`. Otomatis menghapus cache publik CMS.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"title", "content"},
						"properties": fiber.Map{
							"title":    fiber.Map{"type": "string"},
							"excerpt":  fiber.Map{"type": "string", "nullable": true},
							"content":  fiber.Map{"type": "string"},
							"category": fiber.Map{"type": "string"},
							"status":   fiber.Map{"type": "string"},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Artikel diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("title dan content wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
						"404": errResp("Artikel tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus artikel CMS",
					"description": "Memerlukan permission RBAC `cms.manage`. Otomatis menghapus cache publik CMS.",
					"responses": fiber.Map{
						"200": okResp("Artikel dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
					},
				},
			},
			"/api/v1/cms/hero-banners": fiber.Map{
				"post": fiber.Map{
					"summary":     "Buat hero banner CMS",
					"description": "Memerlukan permission RBAC `cms.manage`. Otomatis menghapus cache publik CMS.",
					"requestBody": jsonBody(refSchema("CreateBannerInput")),
					"responses": fiber.Map{
						"201": okResp("Hero banner dibuat", envelopeSchema(refSchema("HeroBanner"), false)),
						"400": errResp("Judul dan imageKey wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
					},
				},
			},
			"/api/v1/cms/hero-banners/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit hero banner CMS",
					"description": "Memerlukan permission RBAC `cms.manage`. Otomatis menghapus cache publik CMS.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"title"},
						"properties": fiber.Map{
							"title":        fiber.Map{"type": "string"},
							"subtitle":     fiber.Map{"type": "string", "nullable": true},
							"displayOrder": fiber.Map{"type": "integer"},
							"isActive":     fiber.Map{"type": "boolean"},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Hero banner diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("title wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
						"404": errResp("Banner tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus hero banner CMS",
					"description": "Memerlukan permission RBAC `cms.manage`. Otomatis menghapus cache publik CMS.",
					"responses": fiber.Map{
						"200": okResp("Hero banner dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
					},
				},
			},
			"/api/v1/cms/announcements": fiber.Map{
				"post": fiber.Map{
					"summary":     "Buat pengumuman CMS",
					"description": "Memerlukan permission RBAC `cms.manage`. Otomatis menghapus cache publik CMS.",
					"requestBody": jsonBody(refSchema("CreateAnnouncementInput")),
					"responses": fiber.Map{
						"201": okResp("Pengumuman dibuat", envelopeSchema(refSchema("Announcement"), false)),
						"400": errResp("Judul dan konten wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
					},
				},
			},
			"/api/v1/cms/announcements/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit pengumuman CMS",
					"description": "Memerlukan permission RBAC `cms.manage`. Otomatis menghapus cache publik CMS.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"title", "content"},
						"properties": fiber.Map{
							"title":    fiber.Map{"type": "string"},
							"content":  fiber.Map{"type": "string"},
							"isPinned": fiber.Map{"type": "boolean"},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Pengumuman diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("title dan content wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
						"404": errResp("Pengumuman tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus pengumuman CMS",
					"description": "Memerlukan permission RBAC `cms.manage`. Otomatis menghapus cache publik CMS.",
					"responses": fiber.Map{
						"200": okResp("Pengumuman dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
					},
				},
			},
			"/api/v1/cms/alumni": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar alumni",
					"description": "Memerlukan permission RBAC `cms.manage`.",
					"parameters":  paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar alumni berpaginasi", envelopeSchema(arrayRefSchema("AlumniRecord"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah data alumni",
					"description": "Memerlukan permission RBAC `cms.manage`.",
					"requestBody": jsonBody(refSchema("AlumniRecord")),
					"responses": fiber.Map{
						"201": okResp("Alumni tersimpan", envelopeSchema(refSchema("AlumniRecord"), false)),
						"400": errResp("Nama lengkap dan tahun lulus wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
					},
				},
			},
			"/api/v1/cms/feedbacks": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar pengaduan publik untuk moderasi",
					"description": "Memerlukan permission RBAC `cms.manage`.",
					"parameters":  append(paginationParams(), queryParam("status", "string", "Filter status moderasi pengaduan", false)),
					"responses": fiber.Map{
						"200": okResp("Daftar pengaduan berpaginasi", envelopeSchema(arrayRefSchema("PublicFeedbackRecord"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
					},
				},
			},
			"/api/v1/cms/feedbacks/{id}/status": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Update status moderasi pengaduan publik",
					"description": "Memerlukan permission RBAC `cms.manage`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"status"},
						"properties": fiber.Map{
							"status": fiber.Map{"type": "string"},
							"note":   fiber.Map{"type": "string"},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Status moderasi diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Status wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission cms.manage"),
					},
				},
			},

			// Administration (TU)
			"/api/v1/administration/students": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar data induk siswa (SIS)",
					"description": "Memerlukan permission RBAC `students.manage`.",
					"parameters":  paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar data induk siswa berpaginasi", envelopeSchema(arrayRefSchema("StudentRecord"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah 1 data induk siswa baru",
					"description": "Memerlukan permission RBAC `students.manage`. Validasi `userId`, `nis`, dan `gender` (`L`/`P`).",
					"requestBody": jsonBody(refSchema("CreateStudentInput")),
					"responses": fiber.Map{
						"201": okResp("Data siswa ditambahkan", envelopeSchema(refSchema("StudentRecord"), false)),
						"400": errResp("Input siswa tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
						"409": errResp("Data siswa sudah terdaftar"),
					},
				},
			},
			"/api/v1/administration/students/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit data induk siswa",
					"description": "Memerlukan permission RBAC `students.manage`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"status"},
						"properties": fiber.Map{
							"status":  fiber.Map{"type": "string"},
							"classId": fiber.Map{"type": "string", "nullable": true},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Data siswa diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("status wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
						"404": errResp("Data siswa tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus data induk siswa",
					"description": "Memerlukan permission RBAC `students.manage`.",
					"responses": fiber.Map{
						"200": okResp("Data siswa dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
						"404": errResp("Data siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/administration/students/bulk": fiber.Map{
				"post": fiber.Map{
					"summary":     "Bulk import data siswa (maks 1000)",
					"description": "Memerlukan permission RBAC `students.manage`. Import batch JSON 1–1.000 baris.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"items"}, "properties": fiber.Map{"items": arrayRefSchema("BulkStudentInput")}}),
					"responses": fiber.Map{
						"200": okResp("Hasil bulk import data siswa", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"inserted": fiber.Map{"type": "integer"}, "failed": fiber.Map{"type": "integer"}, "errors": fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}}}}, false)),
						"400": errResp("Jumlah baris harus 1–1.000"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
					},
				},
			},
			"/api/v1/administration/students/export": fiber.Map{
				"get": fiber.Map{
					"summary":     "Export CSV data siswa",
					"description": "Memerlukan permission RBAC `students.manage`. Mengembalikan file attachment `export-siswa.csv` (anti formula injection).",
					"responses": fiber.Map{
						"200": fiber.Map{"description": "File CSV data siswa", "content": fiber.Map{"text/csv": fiber.Map{"schema": fiber.Map{"type": "string", "format": "binary"}}}},
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
					},
				},
			},
			"/api/v1/administration/staff": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar data GTK",
					"description": "Memerlukan permission RBAC `staff.manage`.",
					"parameters":  paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar data GTK berpaginasi", envelopeSchema(arrayRefSchema("StaffRecord"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission staff.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah 1 data GTK baru",
					"description": "Memerlukan permission RBAC `staff.manage`. Validasi `userId` dan `employmentStatus` (`PNS`/`PPPK`/`HONORER`/`KONTRAK`).",
					"requestBody": jsonBody(refSchema("CreateStaffInput")),
					"responses": fiber.Map{
						"201": okResp("Data GTK ditambahkan", envelopeSchema(refSchema("StaffRecord"), false)),
						"400": errResp("Input GTK tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission staff.manage"),
						"409": errResp("Data GTK sudah terdaftar"),
					},
				},
			},
			"/api/v1/administration/mutations": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar riwayat mutasi siswa",
					"description": "Memerlukan permission RBAC `students.manage`.",
					"parameters": append(
						[]fiber.Map{
							queryParam("mutationType", "string", "Filter jenis mutasi (IN/OUT/GRADUATED/DROPOUT)", false),
							queryParam("year", "integer", "Filter tahun mutasi", false),
						},
						paginationParams()...,
					),
					"responses": fiber.Map{
						"200": okResp("Daftar mutasi siswa berpaginasi", envelopeSchema(arrayRefSchema("StudentMutation"), true)),
						"400": errResp("Filter tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Catat mutasi siswa & perbarui status induk (atomik)",
					"description": "Memerlukan permission RBAC `students.manage`. Dalam 1 transaksi DB menyimpan log ke `student_mutations` sekaligus memperbarui `student_profiles.status`.",
					"requestBody": jsonBody(refSchema("StudentMutationInput")),
					"responses": fiber.Map{
						"201": okResp("Mutasi siswa tersimpan", envelopeSchema(refSchema("StudentMutation"), false)),
						"400": errResp("Input mutasi tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission students.manage"),
						"404": errResp("Profil siswa tidak ditemukan"),
					},
				},
			},
			"/api/v1/administration/incoming-letters": fiber.Map{
				"get": fiber.Map{
					"summary":     "Buku agenda surat masuk",
					"description": "Memerlukan permission RBAC `letters.manage`.",
					"parameters": append(
						[]fiber.Map{
							queryParam("status", "string", "Filter status (RECEIVED/DISPOSED/ARCHIVED)", false),
							queryParam("urgency", "string", "Filter urgensi (NORMAL/URGENT/CONFIDENTIAL)", false),
							queryParam("search", "string", "Cari nomor agenda/surat/pengirim/perihal", false),
						},
						paginationParams()...,
					),
					"responses": fiber.Map{
						"200": okResp("Daftar surat masuk berpaginasi", envelopeSchema(arrayRefSchema("IncomingLetter"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission letters.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Catat surat masuk baru",
					"description": "Memerlukan permission RBAC `letters.manage`.",
					"requestBody": jsonBody(refSchema("IncomingLetterInput")),
					"responses": fiber.Map{
						"201": okResp("Surat masuk tersimpan", envelopeSchema(refSchema("IncomingLetter"), false)),
						"400": errResp("Input surat masuk tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission letters.manage"),
						"409": errResp("Nomor agenda sudah terdaftar"),
					},
				},
			},
			"/api/v1/administration/incoming-letters/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Perbarui surat masuk",
					"description": "Memerlukan permission RBAC `letters.manage`.",
					"requestBody": jsonBody(refSchema("IncomingLetterUpdateInput")),
					"responses": fiber.Map{
						"200": okResp("Surat masuk diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Status atau urgensi tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission letters.manage"),
						"404": errResp("Surat masuk tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus surat masuk",
					"description": "Memerlukan permission RBAC `letters.manage`.",
					"responses": fiber.Map{
						"200": okResp("Surat masuk dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission letters.manage"),
						"404": errResp("Surat masuk tidak ditemukan"),
					},
				},
			},
			"/api/v1/administration/incoming-letters/{id}/dispositions": fiber.Map{
				"get": fiber.Map{
					"summary":     "Riwayat disposisi surat masuk",
					"description": "Menampilkan seluruh instruksi disposisi untuk surat masuk `{id}`.",
					"responses": fiber.Map{
						"200": okResp("Daftar disposisi surat", envelopeSchema(arrayRefSchema("LetterDisposition"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat disposisi surat masuk",
					"description": "Memerlukan permission `approvals.manage` atau `letters.manage`. Otomatis mengubah status surat masuk menjadi `DISPOSED`.",
					"requestBody": jsonBody(refSchema("LetterDispositionInput")),
					"responses": fiber.Map{
						"201": okResp("Disposisi tersimpan", envelopeSchema(refSchema("LetterDisposition"), false)),
						"400": errResp("toUserId dan instruction wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan izin approvals.manage atau letters.manage"),
						"404": errResp("Surat masuk tidak ditemukan"),
					},
				},
			},
			"/api/v1/administration/dispositions/{id}/status": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Perbarui status disposisi",
					"description": "Dapat dilakukan oleh penerima disposisi (`to_user_id = p.ID`) atau pemilik permission `letters.manage`.",
					"requestBody": jsonBody(refSchema("DispositionStatusUpdateInput")),
					"responses": fiber.Map{
						"200": okResp("Status disposisi diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}, "updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("Status tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Hanya penerima disposisi atau TU yang diizinkan"),
						"404": errResp("Disposisi tidak ditemukan"),
					},
				},
			},
			"/api/v1/administration/staff/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit data GTK",
					"description": "Memerlukan permission RBAC `staff.manage`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"employmentStatus"},
						"properties": fiber.Map{
							"employmentStatus": fiber.Map{"type": "string"},
							"positionTitle":    fiber.Map{"type": "string", "nullable": true},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Data GTK diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("employmentStatus wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission staff.manage"),
						"404": errResp("Data GTK tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus data GTK",
					"description": "Memerlukan permission RBAC `staff.manage`.",
					"responses": fiber.Map{
						"200": okResp("Data GTK dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission staff.manage"),
						"404": errResp("Data GTK tidak ditemukan"),
					},
				},
			},
			"/api/v1/administration/staff/bulk": fiber.Map{
				"post": fiber.Map{
					"summary":     "Bulk import data GTK (maks 1000)",
					"description": "Memerlukan permission RBAC `staff.manage`. Import batch JSON 1–1.000 baris.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"items"}, "properties": fiber.Map{"items": arrayRefSchema("BulkStaffInput")}}),
					"responses": fiber.Map{
						"200": okResp("Hasil bulk import data GTK", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"inserted": fiber.Map{"type": "integer"}, "failed": fiber.Map{"type": "integer"}, "errors": fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}}}}, false)),
						"400": errResp("Jumlah baris harus 1–1.000"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission staff.manage"),
					},
				},
			},
			"/api/v1/administration/staff/export": fiber.Map{
				"get": fiber.Map{
					"summary":     "Export CSV data GTK",
					"description": "Memerlukan permission RBAC `staff.manage`. Mengembalikan file attachment `export-gtk.csv`.",
					"responses": fiber.Map{
						"200": fiber.Map{"description": "File CSV data GTK", "content": fiber.Map{"text/csv": fiber.Map{"schema": fiber.Map{"type": "string", "format": "binary"}}}},
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission staff.manage"),
					},
				},
			},
			"/api/v1/administration/letters": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar E-Persuratan",
					"description": "Memerlukan permission RBAC `letters.manage`.",
					"parameters":  paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar surat berpaginasi", envelopeSchema(arrayRefSchema("LetterRecord"), true)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission letters.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat surat otomatis dengan token QR",
					"description": "Memerlukan permission RBAC `letters.manage`.",
					"requestBody": jsonBody(refSchema("CreateLetterInput")),
					"responses": fiber.Map{
						"201": okResp("Surat berhasil dibuat", envelopeSchema(refSchema("LetterRecord"), false)),
						"400": errResp("Kategori dan perihal surat wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission letters.manage"),
					},
				},
			},
			"/api/v1/administration/letters/{id}/status": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Update status surat (ISSUE/REVOKE)",
					"description": "Memerlukan permission RBAC `letters.manage`.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"status"}, "properties": fiber.Map{"status": fiber.Map{"type": "string", "enum": []string{"DRAFT", "WAITING_APPROVAL", "ISSUED", "REVOKED"}}}}),
					"responses": fiber.Map{
						"200": okResp("Status surat diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Status surat tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission letters.manage"),
						"404": errResp("Surat tidak ditemukan"),
					},
				},
			},
			"/api/v1/administration/letters/{id}": fiber.Map{
				"delete": fiber.Map{
					"summary":     "Hapus surat",
					"description": "Memerlukan permission RBAC `letters.manage`.",
					"responses": fiber.Map{
						"200": okResp("Surat dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission letters.manage"),
						"404": errResp("Surat tidak ditemukan"),
					},
				},
			},

			// Facilities (Sarpras & Lab)
			"/api/v1/facilities/rooms": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar Master Data ruangan & laboratorium",
					"description": "Membutuhkan sesi Bearer JWT aktif. Mendukung filter `roomType` dan `activeOnly`.",
					"parameters": []fiber.Map{
						queryParam("roomType", "string", "Filter tipe ruang: CLASSROOM, LAB, HALL, OFFICE, FIELD, OTHER", false),
						queryParam("activeOnly", "boolean", "Tampilkan hanya ruang aktif", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar ruangan", envelopeSchema(arrayRefSchema("RoomRecord"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah ruangan/lab baru",
					"description": "Memerlukan permission RBAC `facilities.manage`.",
					"requestBody": jsonBody(refSchema("RoomRecord")),
					"responses": fiber.Map{
						"201": okResp("Ruangan ditambahkan", envelopeSchema(refSchema("RoomRecord"), false)),
						"400": errResp("Validasi gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission facilities.manage"),
						"409": errResp("DUPLICATE_ROOM_CODE — kode ruangan sudah terdaftar"),
					},
				},
			},
			"/api/v1/facilities/rooms/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Perbarui ruangan/lab",
					"description": "Memerlukan permission RBAC `facilities.manage`.",
					"requestBody": jsonBody(refSchema("RoomRecord")),
					"responses": fiber.Map{
						"200": okResp("Ruangan diperbarui", envelopeSchema(refSchema("RoomRecord"), false)),
						"400": errResp("Validasi gagal"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission facilities.manage"),
						"404": errResp("Ruangan tidak ditemukan"),
						"409": errResp("DUPLICATE_ROOM_CODE — kode ruangan sudah terdaftar"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus ruangan/lab",
					"description": "Memerlukan permission RBAC `facilities.manage`. Ditolak `409 ROOM_IN_USE` bila masih dirujuk jadwal/booking/aset/tiket.",
					"responses": fiber.Map{
						"200": okResp("Ruangan dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission facilities.manage"),
						"404": errResp("Ruangan tidak ditemukan"),
						"409": errResp("ROOM_IN_USE — ruangan masih digunakan oleh data transaksi"),
					},
				},
			},
			"/api/v1/master/academic-years/active": fiber.Map{
				"get": fiber.Map{
					"summary":     "Lookup tahun ajaran & semester aktif",
					"description": "Endpoint read-only lintas role (ter-cache Redis 10 menit).",
					"responses": fiber.Map{
						"200": okResp("Tahun ajaran aktif", envelopeSchema(refSchema("AcademicYearRecord"), false)),
						"401": errResp("Tidak terautentikasi"),
						"404": errResp("Belum ada tahun ajaran aktif"),
					},
				},
			},
			"/api/v1/master/classes": fiber.Map{
				"get": fiber.Map{
					"summary":     "Lookup daftar kelas/rombel ringan",
					"description": "Endpoint read-only lintas role (ter-cache Redis 10 menit).",
					"parameters": []fiber.Map{
						queryParam("academicYear", "string", "Filter tahun ajaran (opsional)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar dropdown kelas", envelopeSchema(arrayRefSchema("LookupClass"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/master/subjects": fiber.Map{
				"get": fiber.Map{
					"summary":     "Lookup daftar mata pelajaran aktif",
					"description": "Endpoint read-only lintas role (ter-cache Redis 10 menit).",
					"responses": fiber.Map{
						"200": okResp("Daftar dropdown mapel", envelopeSchema(arrayRefSchema("LookupSubject"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/master/rooms": fiber.Map{
				"get": fiber.Map{
					"summary":     "Lookup daftar ruangan & lab aktif",
					"description": "Endpoint read-only lintas role (ter-cache Redis 10 menit).",
					"parameters": []fiber.Map{
						queryParam("roomType", "string", "Filter tipe ruang (opsional)", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar dropdown ruangan", envelopeSchema(arrayRefSchema("RoomRecord"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/master/teachers": fiber.Map{
				"get": fiber.Map{
					"summary":     "Lookup daftar guru/GTK ringkas",
					"description": "Endpoint read-only lintas role (ter-cache Redis 10 menit bila tanpa query `search`).",
					"parameters": []fiber.Map{
						queryParam("search", "string", "Cari nama atau NIP", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar dropdown guru", envelopeSchema(arrayRefSchema("LookupTeacher"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/master/students": fiber.Map{
				"get": fiber.Map{
					"summary":     "Lookup autocomplete siswa aktif (ringkas)",
					"description": "Endpoint read-only lintas role tanpa data sensitif alamat/kontak.",
					"parameters": []fiber.Map{
						queryParam("search", "string", "Cari nama atau NIS", false),
						queryParam("classId", "string", "Filter ID kelas", false),
					},
					"responses": fiber.Map{
						"200": okResp("Daftar dropdown siswa", envelopeSchema(arrayRefSchema("LookupStudent"), false)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/facilities/assets": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar inventaris aset & lab CBT",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar aset berpaginasi", envelopeSchema(arrayRefSchema("AssetRecord"), true)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah aset",
					"description": "Memerlukan permission RBAC `assets.manage`.",
					"requestBody": jsonBody(refSchema("AssetRecord")),
					"responses": fiber.Map{
						"201": okResp("Aset ditambahkan", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("assetCode, name, dan location wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission assets.manage"),
					},
				},
			},
			"/api/v1/facilities/assets/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit data aset",
					"description": "Memerlukan permission RBAC `assets.manage`.",
					"requestBody": jsonBody(fiber.Map{
						"type":     "object",
						"required": []string{"name", "location"},
						"properties": fiber.Map{
							"name":      fiber.Map{"type": "string"},
							"location":  fiber.Map{"type": "string"},
							"condition": fiber.Map{"type": "string"},
							"notes":     fiber.Map{"type": "string", "nullable": true},
						},
					}),
					"responses": fiber.Map{
						"200": okResp("Aset diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("name dan location wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission assets.manage"),
						"404": errResp("Aset tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus aset",
					"description": "Memerlukan permission RBAC `assets.manage`.",
					"responses": fiber.Map{
						"200": okResp("Aset dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission assets.manage"),
						"404": errResp("Aset tidak ditemukan"),
					},
				},
			},
			"/api/v1/facilities/tickets": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar tiket kerusakan sarpras",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar tiket kerusakan berpaginasi", envelopeSchema(arrayRefSchema("FacilityTicket"), true)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Buat tiket kerusakan",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"requestBody": jsonBody(refSchema("CreateTicketInput")),
					"responses": fiber.Map{
						"201": okResp("Tiket kerusakan dibuat", envelopeSchema(refSchema("FacilityTicket"), false)),
						"400": errResp("Lokasi, judul, dan deskripsi wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/facilities/tickets/{id}/status": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Update status tiket kerusakan",
					"description": "Memerlukan permission RBAC `facilities.manage`.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"status"}, "properties": fiber.Map{"status": fiber.Map{"type": "string"}}}),
					"responses": fiber.Map{
						"200": okResp("Status tiket diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Format JSON tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission facilities.manage"),
					},
				},
			},
			"/api/v1/facilities/bookings": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar booking ruang",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar booking ruang berpaginasi", envelopeSchema(arrayRefSchema("RoomBooking"), true)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Ajukan booking ruang",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"requestBody": jsonBody(refSchema("CreateBookingInput")),
					"responses": fiber.Map{
						"201": okResp("Booking ruang tersimpan", envelopeSchema(refSchema("RoomBooking"), false)),
						"400": errResp("Ruang, keperluan, dan rentang waktu valid wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
					},
				},
			},
			"/api/v1/facilities/bookings/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Approve/reject booking ruang",
					"description": "Memerlukan permission RBAC `bookings.manage`.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"status"}, "properties": fiber.Map{"status": fiber.Map{"type": "string", "enum": []string{"APPROVED", "REJECTED", "CANCELLED"}}}}),
					"responses": fiber.Map{
						"200": okResp("Status booking diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}}, false)),
						"400": errResp("Status booking tidak valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission bookings.manage"),
						"404": errResp("Booking tidak ditemukan"),
					},
				},
			},
			"/api/v1/facilities/lab-logs": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar log penggunaan laboratorium",
					"description": "Memerlukan permission RBAC `facilities.manage`.",
					"parameters":  []fiber.Map{queryParam("labName", "string", "Filter nama laboratorium", false)},
					"responses": fiber.Map{
						"200": okResp("Daftar log laboratorium", envelopeSchema(arrayRefSchema("LabUsageLog"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission facilities.manage"),
					},
				},
				"post": fiber.Map{
					"summary":     "Catat log penggunaan laboratorium",
					"description": "Memerlukan permission RBAC `facilities.manage`.",
					"requestBody": jsonBody(refSchema("LabUsageLog")),
					"responses": fiber.Map{
						"201": okResp("Log laboratorium tersimpan", envelopeSchema(refSchema("LabUsageLog"), false)),
						"400": errResp("labName dan purpose wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission facilities.manage"),
					},
				},
			},

			// Library & Lab
			"/api/v1/library/books": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar katalog buku",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar katalog buku berpaginasi", envelopeSchema(arrayRefSchema("LibraryBook"), true)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Tambah buku",
					"description": "Memerlukan permission RBAC `library.manage`.",
					"requestBody": jsonBody(refSchema("CreateBookInput")),
					"responses": fiber.Map{
						"201": okResp("Buku ditambahkan", envelopeSchema(refSchema("LibraryBook"), false)),
						"400": errResp("Judul dan totalCopies (>=1) wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission library.manage"),
					},
				},
			},
			"/api/v1/library/books/{id}": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Edit data buku",
					"description": "Memerlukan permission RBAC `library.manage`.",
					"requestBody": jsonBody(refSchema("CreateBookInput")),
					"responses": fiber.Map{
						"200": okResp("Buku diperbarui", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"updated": fiber.Map{"type": "boolean"}}}, false)),
						"400": errResp("title dan totalCopies (>=1) wajib valid"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission library.manage"),
						"404": errResp("Buku tidak ditemukan"),
					},
				},
				"delete": fiber.Map{
					"summary":     "Hapus buku",
					"description": "Memerlukan permission RBAC `library.manage`.",
					"responses": fiber.Map{
						"200": okResp("Buku dihapus", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"deleted": fiber.Map{"type": "boolean"}}}, false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission library.manage"),
						"404": errResp("Buku tidak ditemukan"),
					},
				},
			},
			"/api/v1/library/books/bulk": fiber.Map{
				"post": fiber.Map{
					"summary":     "Bulk import katalog buku (maks 1000)",
					"description": "Memerlukan permission RBAC `library.manage`. Import batch JSON 1–1.000 baris.",
					"requestBody": jsonBody(fiber.Map{"type": "object", "required": []string{"items"}, "properties": fiber.Map{"items": arrayRefSchema("CreateBookInput")}}),
					"responses": fiber.Map{
						"200": okResp("Hasil bulk import katalog buku", envelopeSchema(fiber.Map{"type": "object", "properties": fiber.Map{"inserted": fiber.Map{"type": "integer"}, "failed": fiber.Map{"type": "integer"}, "errors": fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}}}}, false)),
						"400": errResp("Jumlah baris harus 1–1.000"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission library.manage"),
					},
				},
			},
			"/api/v1/library/books/export": fiber.Map{
				"get": fiber.Map{
					"summary":     "Export CSV katalog buku",
					"description": "Memerlukan permission RBAC `library.manage`. Mengembalikan file attachment `export-buku-perpustakaan.csv`.",
					"responses": fiber.Map{
						"200": fiber.Map{"description": "File CSV katalog buku", "content": fiber.Map{"text/csv": fiber.Map{"schema": fiber.Map{"type": "string", "format": "binary"}}}},
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission library.manage"),
					},
				},
			},
			"/api/v1/library/loans": fiber.Map{
				"get": fiber.Map{
					"summary":     "Daftar sirkulasi peminjaman buku",
					"description": "Membutuhkan sesi Bearer JWT aktif.",
					"parameters":  paginationParams(),
					"responses": fiber.Map{
						"200": okResp("Daftar peminjaman berpaginasi", envelopeSchema(arrayRefSchema("LibraryLoan"), true)),
						"401": errResp("Tidak terautentikasi"),
					},
				},
				"post": fiber.Map{
					"summary":     "Catat peminjaman buku",
					"description": "Memerlukan permission RBAC `library.manage`.",
					"requestBody": jsonBody(refSchema("CreateLoanInput")),
					"responses": fiber.Map{
						"201": okResp("Peminjaman tersimpan", envelopeSchema(refSchema("LibraryLoan"), false)),
						"400": errResp("bookId dan borrowerUserId wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission library.manage"),
						"409": errResp("Stok buku habis"),
					},
				},
			},
			"/api/v1/library/loans/{id}/return": fiber.Map{
				"patch": fiber.Map{
					"summary":     "Catat pengembalian buku & hitung denda",
					"description": "Memerlukan permission RBAC `library.manage`.",
					"responses": fiber.Map{
						"200": okResp("Pengembalian buku tercatat", envelopeSchema(refSchema("LibraryLoan"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission library.manage"),
						"404": errResp("Transaksi peminjaman tidak ditemukan"),
					},
				},
			},

			// Files (Local Private Storage Streaming)
			"/api/v1/files/upload": fiber.Map{
				"post": fiber.Map{
					"summary":     "Upload dokumen privat ke penyimpanan lokal (magic-byte sniff)",
					"description": "Upload multipart/form-data dengan field `file` ke penyimpanan privat lokal (`localfs`, proteksi path traversal). Maksimal 10 MB; hanya PDF, JPEG, PNG, dan WebP yang diverifikasi via magic-byte sniffing.",
					"requestBody": fiber.Map{
						"required": true,
						"content": fiber.Map{
							"multipart/form-data": fiber.Map{
								"schema": fiber.Map{
									"type":     "object",
									"required": []string{"file"},
									"properties": fiber.Map{
										"file": fiber.Map{"type": "string", "format": "binary", "description": "File PDF, JPEG, PNG, atau WebP (maks 10 MB)"},
									},
								},
							},
						},
					},
					"responses": fiber.Map{
						"201": okResp("File berhasil diunggah ke penyimpanan lokal privat", envelopeSchema(refSchema("FileUploadResult"), false)),
						"400": errResp("Field file wajib ada atau format/isi file tidak diizinkan"),
						"401": errResp("Tidak terautentikasi"),
						"413": errResp("Ukuran file melebihi 10 MB"),
						"502": errResp("Gagal menyimpan dokumen ke penyimpanan lokal"),
						"503": errResp("Layanan penyimpanan belum dikonfigurasi"),
					},
				},
			},
			"/api/v1/files/{id}": fiber.Map{
				"get": fiber.Map{
					"summary":     "Streaming dokumen privat dari penyimpanan lokal (no-store)",
					"description": "Memverifikasi RBAC/kepemilikan dokumen (`CanReadFile`, termasuk `report_card`, `finance_receipt`, dan `finance_spj`) sebelum men-stream objek privat dari `localfs` dengan header `Cache-Control: private, no-store`.",
					"responses": fiber.Map{
						"200": fiber.Map{
							"description": "Binary stream dokumen privat",
							"content": fiber.Map{
								"application/octet-stream": fiber.Map{"schema": fiber.Map{"type": "string", "format": "binary"}},
							},
						},
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin mengakses dokumen ini"),
						"404": errResp("Dokumen tidak ditemukan"),
						"502": errResp("Gagal membaca dokumen dari penyimpanan lokal"),
						"503": errResp("Layanan penyimpanan belum dikonfigurasi"),
					},
				},
			},

			// Worker & Monitor
			"/api/v1/monitor": fiber.Map{
				"get": fiber.Map{
					"summary":     "Live Traffic Monitor upstream Moodle",
					"description": "Membaca moodle_upstream.log secara reverse stream dari EOF. Memerlukan permission RBAC `admin.monitor`.",
					"responses": fiber.Map{
						"200": okResp("Snapshot metrik trafik upstream Moodle", envelopeSchema(refSchema("TrafficMonitor"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.monitor"),
						"500": errResp("Kesalahan internal server"),
						"503": errResp("Log lalu lintas Moodle belum tersedia atau tidak dapat dibaca"),
					},
				},
			},
			"/api/v1/attendance/scan": fiber.Map{
				"post": fiber.Map{
					"summary":     "Producer burst scan presensi pagi (Redis queue)",
					"description": "Memvalidasi payload scan QR/RFID lalu mendorong ke Redis queue:attendance:burst agar diproses batch oleh AttendanceWorker.",
					"requestBody": jsonBody(refSchema("AttendanceScanInput")),
					"responses": fiber.Map{
						"202": okResp("Scan presensi berhasil masuk antrean Redis", envelopeSchema(refSchema("AttendanceScanResult"), false)),
						"400": errResp("Payload tidak valid atau studentId/nisn wajib diisi"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Tidak memiliki izin"),
						"500": errResp("Gagal mengantrekan scan presensi"),
						"503": errResp("Antrean presensi belum tersedia"),
					},
				},
			},
			"/api/v1/admin/dlq": fiber.Map{
				"get": fiber.Map{
					"summary":     "Monitoring panjang antrean Redis & DLQ",
					"description": "Memerlukan permission RBAC `admin.manage`. Mengembalikan jumlah item pada antrean aktif dan dead-letter queue.",
					"responses": fiber.Map{
						"200": okResp("Panjang seluruh antrean Redis & DLQ", envelopeSchema(refSchema("DLQStatus"), false)),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
						"500": errResp("Gagal membaca status antrean DLQ"),
						"503": errResp("Koneksi Redis tidak tersedia"),
					},
				},
			},
			"/api/v1/admin/dlq/retry": fiber.Map{
				"post": fiber.Map{
					"summary":     "Retry manual item dari DLQ ke antrean aktif",
					"description": "Memerlukan permission RBAC `admin.manage`. Memindahkan item dari DLQ (`attendance` atau `jobs`) kembali ke antrean aktif.",
					"requestBody": jsonBody(refSchema("DLQRetryRequest")),
					"responses": fiber.Map{
						"200": okResp("Hasil pemindahan item DLQ ke antrean aktif", envelopeSchema(refSchema("DLQRetryResult"), false)),
						"400": errResp("Format JSON tidak valid atau nilai queue bukan 'attendance'/'jobs'"),
						"401": errResp("Tidak terautentikasi"),
						"403": errResp("Memerlukan permission admin.manage"),
						"500": errResp("Gagal memindahkan item dari DLQ"),
						"503": errResp("Koneksi Redis tidak tersedia"),
					},
				},
			},
		},
		"components": fiber.Map{
			"securitySchemes": fiber.Map{
				"bearerAuth":     fiber.Map{"type": "http", "scheme": "bearer", "bearerFormat": "JWT"},
				"moodleSyncAuth": fiber.Map{"type": "http", "scheme": "bearer", "description": "Static Bearer token untuk integrasi Moodle LMS/CBT (MOODLE_SYNC_TOKEN)"},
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
				"AuthCallbackData": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"accessToken": fiber.Map{"type": "string"},
						"tokenType":   fiber.Map{"type": "string", "example": "Bearer"},
						"expiresIn":   fiber.Map{"type": "integer", "example": 3600},
						"user":        refSchema("AuthUser"),
					},
					"required": []string{"accessToken", "tokenType", "expiresIn", "user"},
				},
				"User": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":        fiber.Map{"type": "string"},
						"ssoSub":    fiber.Map{"type": "string"},
						"username":  fiber.Map{"type": "string"},
						"email":     fiber.Map{"type": "string"},
						"fullName":  fiber.Map{"type": "string"},
						"isActive":  fiber.Map{"type": "boolean"},
						"createdAt": fiber.Map{"type": "string", "format": "date-time"},
						"updatedAt": fiber.Map{"type": "string", "format": "date-time"},
					},
					"required": []string{"id", "ssoSub", "username", "email", "fullName", "isActive"},
				},
				"Role": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":          fiber.Map{"type": "string"},
						"code":        fiber.Map{"type": "string"},
						"name":        fiber.Map{"type": "string"},
						"description": fiber.Map{"type": "string"},
					},
					"required": []string{"id", "code", "name"},
				},
				"UserRole": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"userId":       fiber.Map{"type": "string"},
						"roleId":       fiber.Map{"type": "string"},
						"roleCode":     fiber.Map{"type": "string"},
						"scopeClassId": fiber.Map{"type": "string", "nullable": true},
						"assignedAt":   fiber.Map{"type": "string", "format": "date-time"},
					},
					"required": []string{"id", "userId", "roleId", "roleCode", "assignedAt"},
				},
				"UserDetail": fiber.Map{
					"allOf": []fiber.Map{
						refSchema("User"),
						{
							"type": "object",
							"properties": fiber.Map{
								"assignments": arrayRefSchema("UserRole"),
							},
							"required": []string{"assignments"},
						},
					},
				},
				"ParentStudentLink": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":               fiber.Map{"type": "string"},
						"parentUserId":     fiber.Map{"type": "string"},
						"studentProfileId": fiber.Map{"type": "string"},
						"relationship":     fiber.Map{"type": "string"},
						"isPrimary":        fiber.Map{"type": "boolean"},
						"createdAt":        fiber.Map{"type": "string", "format": "date-time"},
					},
					"required": []string{"id", "parentUserId", "studentProfileId", "relationship", "isPrimary"},
				},
				"AuditLog": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":         fiber.Map{"type": "integer", "format": "int64"},
						"actorId":    fiber.Map{"type": "string", "nullable": true},
						"action":     fiber.Map{"type": "string"},
						"entityType": fiber.Map{"type": "string"},
						"entityId":   fiber.Map{"type": "string", "nullable": true},
						"ipAddress":  fiber.Map{"type": "string", "nullable": true},
						"userAgent":  fiber.Map{"type": "string", "nullable": true},
						"metadata":   fiber.Map{"type": "object", "additionalProperties": true},
						"createdAt":  fiber.Map{"type": "string", "format": "date-time"},
					},
					"required": []string{"id", "action", "entityType", "createdAt"},
				},
				"MoodleClassInfo": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"name":         fiber.Map{"type": "string"},
						"gradeLevel":   fiber.Map{"type": "integer"},
						"academicYear": fiber.Map{"type": "string"},
					},
					"required": []string{"id", "name", "gradeLevel", "academicYear"},
				},
				"MoodleUserProfile": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":             fiber.Map{"type": "string"},
						"username":       fiber.Map{"type": "string"},
						"email":          fiber.Map{"type": "string"},
						"fullName":       fiber.Map{"type": "string"},
						"idNumber":       fiber.Map{"type": "string"},
						"roles":          fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}},
						"moodleRole":     fiber.Map{"type": "string", "enum": []string{"student", "editingteacher", "manager"}},
						"isActive":       fiber.Map{"type": "boolean"},
						"class":          refSchema("MoodleClassInfo"),
						"cohortIdNumber": fiber.Map{"type": "string"},
					},
					"required": []string{"id", "username", "email", "fullName", "idNumber", "roles", "moodleRole", "isActive"},
				},
				"TrafficLogEntry": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"timestamp": fiber.Map{"type": "string"},
						"worker":    fiber.Map{"type": "string", "example": "smpn29-lms1"},
						"status":    fiber.Map{"type": "integer", "example": 200},
						"latencyMs": fiber.Map{"type": "number", "example": 85.4},
						"method":    fiber.Map{"type": "string", "example": "GET"},
						"path":      fiber.Map{"type": "string", "example": "/mod/quiz/view.php"},
						"raw":       fiber.Map{"type": "string"},
					},
					"required": []string{"timestamp", "worker", "status", "latencyMs"},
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
						"recentLogs":         arrayRefSchema("TrafficLogEntry"),
					},
					"required": []string{"totalRequests", "activeWorkers", "activeWorkerCount", "avgLatencyMs", "error5xxPercent", "workerDistribution", "recentLogs"},
				},
				"AttendanceScanInput": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"studentId": fiber.Map{"type": "string", "description": "UUID student_profiles (opsional jika nisn diisi)"},
						"nisn":      fiber.Map{"type": "string", "description": "NISN siswa (opsional jika studentId diisi)"},
						"timestamp": fiber.Map{"type": "string", "format": "date-time"},
						"method":    fiber.Map{"type": "string", "example": "QR"},
						"deviceId":  fiber.Map{"type": "string", "example": "GATE-01"},
						"status":    fiber.Map{"type": "string", "example": "PRESENT"},
					},
				},
				"AttendanceScanResult": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"queued": fiber.Map{"type": "boolean", "example": true},
						"queue":  fiber.Map{"type": "string", "example": "queue:attendance:burst"},
					},
					"required": []string{"queued", "queue"},
				},
				"DLQStatus": fiber.Map{
					"type":                 "object",
					"additionalProperties": fiber.Map{"type": "integer", "format": "int64"},
					"example": fiber.Map{
						"queue:attendance:burst": 0,
						"queue:attendance:dlq":   0,
						"queue:jobs:async":       0,
						"queue:jobs:dlq":         0,
					},
				},
				"DLQRetryRequest": fiber.Map{
					"type":     "object",
					"required": []string{"queue"},
					"properties": fiber.Map{
						"queue": fiber.Map{"type": "string", "enum": []string{"attendance", "jobs"}},
						"limit": fiber.Map{"type": "integer", "minimum": 1, "maximum": 500, "default": 100},
					},
				},
				"DLQRetryResult": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"source": fiber.Map{"type": "string", "example": "queue:attendance:dlq"},
						"target": fiber.Map{"type": "string", "example": "queue:attendance:burst"},
						"moved":  fiber.Map{"type": "integer"},
					},
					"required": []string{"source", "target", "moved"},
				},
				"ExecutiveKPI": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"activeStudents":   fiber.Map{"type": "integer", "format": "int64"},
						"totalStaff":       fiber.Map{"type": "integer", "format": "int64"},
						"totalClasses":     fiber.Map{"type": "integer", "format": "int64"},
						"pendingApprovals": fiber.Map{"type": "integer", "format": "int64"},
						"openEwsAlerts":    fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"ApprovalItem": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":         fiber.Map{"type": "string"},
						"entityType": fiber.Map{"type": "string"},
						"entityId":   fiber.Map{"type": "string"},
						"title":      fiber.Map{"type": "string"},
						"status":     fiber.Map{"type": "string"},
						"notes":      fiber.Map{"type": "string", "nullable": true},
						"decidedAt":  fiber.Map{"type": "string", "format": "date-time", "nullable": true},
						"createdAt":  fiber.Map{"type": "string", "format": "date-time"},
					},
				},
				"EWSAlert": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"studentName":      fiber.Map{"type": "string"},
						"absentDays30d":    fiber.Map{"type": "integer", "format": "int64"},
						"violationPoints":  fiber.Map{"type": "integer", "format": "int64"},
						"riskLevel":        fiber.Map{"type": "string"},
					},
				},
				"SupervisionRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":              fiber.Map{"type": "string"},
						"teacherId":       fiber.Map{"type": "string"},
						"supervisorId":    fiber.Map{"type": "string"},
						"academicYear":    fiber.Map{"type": "string"},
						"semester":        fiber.Map{"type": "integer"},
						"supervisionType": fiber.Map{"type": "string"},
						"visitDate":       fiber.Map{"type": "string"},
						"score":           fiber.Map{"type": "number", "nullable": true},
						"notes":           fiber.Map{"type": "string", "nullable": true},
						"status":          fiber.Map{"type": "string"},
					},
				},
				"ScheduleItem": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"academicYear": fiber.Map{"type": "string"},
						"semester":     fiber.Map{"type": "integer"},
						"classId":      fiber.Map{"type": "string"},
						"subjectId":    fiber.Map{"type": "string"},
						"teacherId":    fiber.Map{"type": "string"},
						"roomName":     fiber.Map{"type": "string", "nullable": true},
						"dayOfWeek":    fiber.Map{"type": "integer"},
						"startTime":    fiber.Map{"type": "string"},
						"endTime":      fiber.Map{"type": "string"},
					},
				},
				"TeachingDocumentSummary": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"teacherId":    fiber.Map{"type": "string"},
						"subjectId":    fiber.Map{"type": "string"},
						"gradeLevel":   fiber.Map{"type": "integer"},
						"academicYear": fiber.Map{"type": "string"},
						"semester":     fiber.Map{"type": "integer"},
						"docType":      fiber.Map{"type": "string"},
						"title":        fiber.Map{"type": "string"},
						"status":       fiber.Map{"type": "string"},
					},
				},
				"ReportCardProgress": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"classId":   fiber.Map{"type": "string"},
						"className": fiber.Map{"type": "string"},
						"total":     fiber.Map{"type": "integer", "format": "int64"},
						"published": fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"AttendanceInput": fiber.Map{
					"type":     "object",
					"required": []string{"studentProfileId", "date", "status"},
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"classId":          fiber.Map{"type": "string", "nullable": true},
						"date":             fiber.Map{"type": "string", "format": "date"},
						"status":           fiber.Map{"type": "string"},
						"notes":            fiber.Map{"type": "string", "nullable": true},
					},
				},
				"AttendanceSummary": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"date":       fiber.Map{"type": "string"},
						"present":    fiber.Map{"type": "integer", "format": "int64"},
						"late":       fiber.Map{"type": "integer", "format": "int64"},
						"sick":       fiber.Map{"type": "integer", "format": "int64"},
						"permission": fiber.Map{"type": "integer", "format": "int64"},
						"absent":     fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"LeaveRequest": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":               fiber.Map{"type": "string"},
						"studentProfileId": fiber.Map{"type": "string"},
						"startDate":        fiber.Map{"type": "string"},
						"endDate":          fiber.Map{"type": "string"},
						"reasonType":       fiber.Map{"type": "string"},
						"reasonDetail":     fiber.Map{"type": "string"},
						"status":           fiber.Map{"type": "string"},
					},
				},
				"CreateLeaveRequestInput": fiber.Map{
					"type":     "object",
					"required": []string{"studentProfileId", "startDate", "endDate", "reasonDetail"},
					"properties": fiber.Map{
						"studentProfileId":  fiber.Map{"type": "string"},
						"startDate":         fiber.Map{"type": "string", "format": "date"},
						"endDate":           fiber.Map{"type": "string", "format": "date"},
						"reasonType":        fiber.Map{"type": "string"},
						"reasonDetail":      fiber.Map{"type": "string"},
						"attachmentFileKey": fiber.Map{"type": "string", "nullable": true, "description": "Kunci file lampiran opsional (hasil upload ke /api/v1/files/upload)"},
					},
				},
				"DisciplinePoint": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":               fiber.Map{"type": "string"},
						"studentProfileId": fiber.Map{"type": "string"},
						"pointType":        fiber.Map{"type": "string"},
						"category":         fiber.Map{"type": "string"},
						"points":           fiber.Map{"type": "integer"},
						"description":      fiber.Map{"type": "string"},
						"occurredOn":       fiber.Map{"type": "string"},
					},
				},
				"ExtracurricularItem": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":       fiber.Map{"type": "string"},
						"name":     fiber.Map{"type": "string"},
						"schedule": fiber.Map{"type": "string", "nullable": true},
						"isActive": fiber.Map{"type": "boolean"},
					},
				},
				"ExtracurricularMember": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":               fiber.Map{"type": "string"},
						"studentProfileId": fiber.Map{"type": "string"},
						"studentName":      fiber.Map{"type": "string"},
						"academicYear":     fiber.Map{"type": "string"},
						"memberRole":       fiber.Map{"type": "string"},
					},
				},
				"StudentAchievement": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":               fiber.Map{"type": "string"},
						"studentProfileId": fiber.Map{"type": "string"},
						"title":            fiber.Map{"type": "string"},
						"level":            fiber.Map{"type": "string"},
						"rankLabel":        fiber.Map{"type": "string"},
						"organizer":        fiber.Map{"type": "string", "nullable": true},
						"eventDate":        fiber.Map{"type": "string"},
						"certificateKey":   fiber.Map{"type": "string", "nullable": true},
					},
				},
				"PPDBMPLSRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"fullName":     fiber.Map{"type": "string"},
						"nisn":         fiber.Map{"type": "string", "nullable": true},
						"programType":  fiber.Map{"type": "string", "enum": []string{"PPDB", "MPLS"}},
						"academicYear": fiber.Map{"type": "string"},
						"groupName":    fiber.Map{"type": "string", "nullable": true},
						"status":       fiber.Map{"type": "string"},
						"notes":        fiber.Map{"type": "string", "nullable": true},
					},
				},
				"CounselingReferral": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":               fiber.Map{"type": "string"},
						"studentProfileId": fiber.Map{"type": "string"},
						"referredBy":       fiber.Map{"type": "string"},
						"reason":           fiber.Map{"type": "string"},
						"urgency":          fiber.Map{"type": "string"},
						"status":           fiber.Map{"type": "string"},
						"createdAt":        fiber.Map{"type": "string", "format": "date-time"},
					},
				},
				"CounselingLog": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":               fiber.Map{"type": "string"},
						"studentProfileId": fiber.Map{"type": "string"},
						"counselorId":      fiber.Map{"type": "string"},
						"sessionDate":      fiber.Map{"type": "string"},
						"category":         fiber.Map{"type": "string"},
						"riskLevel":        fiber.Map{"type": "string"},
						"summary":          fiber.Map{"type": "string"},
						"actionPlan":       fiber.Map{"type": "string", "nullable": true},
						"status":           fiber.Map{"type": "string"},
					},
				},
				"CounselingLogInput": fiber.Map{
					"type":     "object",
					"required": []string{"studentProfileId", "sessionDate", "category", "summary"},
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"sessionDate":      fiber.Map{"type": "string", "format": "date"},
						"category":         fiber.Map{"type": "string"},
						"riskLevel":        fiber.Map{"type": "string"},
						"summary":          fiber.Map{"type": "string"},
						"actionPlan":       fiber.Map{"type": "string", "nullable": true},
					},
				},
				"LessonJournal": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":          fiber.Map{"type": "string"},
						"scheduleId":  fiber.Map{"type": "string"},
						"teacherId":   fiber.Map{"type": "string"},
						"lessonDate":  fiber.Map{"type": "string"},
						"topic":       fiber.Map{"type": "string"},
						"notes":       fiber.Map{"type": "string", "nullable": true},
						"absentCount": fiber.Map{"type": "integer"},
					},
				},
				"HomeroomStudent": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":       fiber.Map{"type": "string"},
						"nis":      fiber.Map{"type": "string"},
						"fullName": fiber.Map{"type": "string"},
						"gender":   fiber.Map{"type": "string"},
						"classId":  fiber.Map{"type": "string", "nullable": true},
						"status":   fiber.Map{"type": "string"},
					},
				},
				"StudentOverview": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"todaySchedules":   arrayRefSchema("ScheduleItem"),
						"todayAttendance":  fiber.Map{"type": "string", "nullable": true},
						"violationPoints":  fiber.Map{"type": "integer", "format": "int64"},
						"meritPoints":      fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"ReportCardItem": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"academicYear": fiber.Map{"type": "string"},
						"semester":     fiber.Map{"type": "integer"},
						"isPublished":  fiber.Map{"type": "boolean"},
					},
				},
				"ChildSummary": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"fullName":         fiber.Map{"type": "string"},
						"nis":              fiber.Map{"type": "string"},
						"className":        fiber.Map{"type": "string", "nullable": true},
						"relationship":     fiber.Map{"type": "string"},
					},
				},
				"FundSourceBreakdown": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"fundSource": fiber.Map{"type": "string"},
						"allocated":  fiber.Map{"type": "integer", "format": "int64"},
						"income":     fiber.Map{"type": "integer", "format": "int64"},
						"expense":    fiber.Map{"type": "integer", "format": "int64"},
						"balance":    fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"FinanceOverview": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"fiscalYear":                fiber.Map{"type": "integer"},
						"totalAllocated":            fiber.Map{"type": "integer", "format": "int64"},
						"totalCommitted":            fiber.Map{"type": "integer", "format": "int64"},
						"totalRealized":             fiber.Map{"type": "integer", "format": "int64"},
						"remainingBudget":           fiber.Map{"type": "integer", "format": "int64"},
						"totalIncome":               fiber.Map{"type": "integer", "format": "int64"},
						"totalExpense":              fiber.Map{"type": "integer", "format": "int64"},
						"currentBalance":            fiber.Map{"type": "integer", "format": "int64"},
						"realizationPercent":        fiber.Map{"type": "number"},
						"pendingDisbursementsCount": fiber.Map{"type": "integer", "format": "int64"},
						"pendingApprovalsCount":     fiber.Map{"type": "integer", "format": "int64"},
						"awaitingSpjCount":          fiber.Map{"type": "integer", "format": "int64"},
						"breakdownByFundSource":     arrayRefSchema("FundSourceBreakdown"),
					},
				},
				"BudgetPlanImportInput": fiber.Map{
					"type":     "object",
					"required": []string{"items"},
					"properties": fiber.Map{
						"items": fiber.Map{"type": "array", "maxItems": 1000, "items": refSchema("BudgetPlanInput")},
					},
				},
				"SPJDocument": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":             fiber.Map{"type": "string"},
						"disbursementId": fiber.Map{"type": "string"},
						"docType":        fiber.Map{"type": "string", "enum": []string{"RECEIPT", "TAX_INVOICE", "BAST", "PHOTO", "OTHER"}},
						"title":          fiber.Map{"type": "string"},
						"fileKey":        fiber.Map{"type": "string"},
						"uploadedBy":     fiber.Map{"type": "string", "nullable": true},
						"createdAt":      fiber.Map{"type": "string", "nullable": true},
					},
				},
				"SPJDocumentInput": fiber.Map{
					"type":     "object",
					"required": []string{"docType", "title", "fileKey"},
					"properties": fiber.Map{
						"docType": fiber.Map{"type": "string", "enum": []string{"RECEIPT", "TAX_INVOICE", "BAST", "PHOTO", "OTHER"}},
						"title":   fiber.Map{"type": "string"},
						"fileKey": fiber.Map{"type": "string"},
					},
				},
				"RealizationRow": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"fundSource":         fiber.Map{"type": "string"},
						"accountCode":        fiber.Map{"type": "string"},
						"activityName":       fiber.Map{"type": "string"},
						"allocatedAmount":    fiber.Map{"type": "integer", "format": "int64"},
						"realizedAmount":     fiber.Map{"type": "integer", "format": "int64"},
						"remainingAmount":    fiber.Map{"type": "integer", "format": "int64"},
						"realizationPercent": fiber.Map{"type": "number"},
						"verifiedSpjCount":   fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"BudgetPlan": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":              fiber.Map{"type": "string"},
						"fiscalYear":      fiber.Map{"type": "integer"},
						"fundSource":      fiber.Map{"type": "string", "enum": []string{"BOS", "BOP", "COMMITTEE", "OTHER"}},
						"accountCode":     fiber.Map{"type": "string"},
						"activityName":    fiber.Map{"type": "string"},
						"allocatedAmount": fiber.Map{"type": "integer", "format": "int64"},
						"realizedAmount":  fiber.Map{"type": "integer", "format": "int64"},
						"remainingAmount": fiber.Map{"type": "integer", "format": "int64"},
						"status":          fiber.Map{"type": "string", "enum": []string{"DRAFT", "APPROVED", "CLOSED"}},
						"createdBy":       fiber.Map{"type": "string", "nullable": true},
					},
				},
				"BudgetPlanInput": fiber.Map{
					"type":     "object",
					"required": []string{"fiscalYear", "fundSource", "accountCode", "activityName", "allocatedAmount"},
					"properties": fiber.Map{
						"fiscalYear":      fiber.Map{"type": "integer", "example": 2027},
						"fundSource":      fiber.Map{"type": "string", "enum": []string{"BOS", "BOP", "COMMITTEE", "OTHER"}},
						"accountCode":     fiber.Map{"type": "string"},
						"activityName":    fiber.Map{"type": "string"},
						"allocatedAmount": fiber.Map{"type": "integer", "format": "int64", "minimum": 1},
						"status":          fiber.Map{"type": "string", "enum": []string{"DRAFT", "APPROVED", "CLOSED"}},
					},
				},
				"BudgetPlanUpdateInput": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"fundSource":      fiber.Map{"type": "string", "enum": []string{"BOS", "BOP", "COMMITTEE", "OTHER"}},
						"accountCode":     fiber.Map{"type": "string"},
						"activityName":    fiber.Map{"type": "string"},
						"allocatedAmount": fiber.Map{"type": "integer", "format": "int64"},
						"status":          fiber.Map{"type": "string", "enum": []string{"DRAFT", "APPROVED", "CLOSED"}},
					},
				},
				"CashTransaction": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":              fiber.Map{"type": "string"},
						"budgetPlanId":    fiber.Map{"type": "string", "nullable": true},
						"transactionDate": fiber.Map{"type": "string", "format": "date"},
						"transactionType": fiber.Map{"type": "string", "enum": []string{"INCOME", "EXPENSE"}},
						"fundSource":      fiber.Map{"type": "string", "enum": []string{"BOS", "BOP", "COMMITTEE", "OTHER"}},
						"amount":          fiber.Map{"type": "integer", "format": "int64"},
						"description":     fiber.Map{"type": "string"},
						"receiptNumber":   fiber.Map{"type": "string", "nullable": true},
						"receiptFileKey":  fiber.Map{"type": "string", "nullable": true},
						"recordedBy":      fiber.Map{"type": "string", "nullable": true},
					},
				},
				"CashTransactionInput": fiber.Map{
					"type":     "object",
					"required": []string{"transactionType", "fundSource", "amount", "description"},
					"properties": fiber.Map{
						"budgetPlanId":    fiber.Map{"type": "string", "nullable": true},
						"transactionDate": fiber.Map{"type": "string", "format": "date"},
						"transactionType": fiber.Map{"type": "string", "enum": []string{"INCOME", "EXPENSE"}},
						"fundSource":      fiber.Map{"type": "string", "enum": []string{"BOS", "BOP", "COMMITTEE", "OTHER"}},
						"amount":          fiber.Map{"type": "integer", "format": "int64", "minimum": 1},
						"description":     fiber.Map{"type": "string"},
						"receiptNumber":   fiber.Map{"type": "string", "nullable": true},
						"receiptFileKey":  fiber.Map{"type": "string", "nullable": true},
					},
				},
				"CashTransactionUpdateInput": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"amount":         fiber.Map{"type": "integer", "format": "int64"},
						"description":    fiber.Map{"type": "string"},
						"receiptNumber":  fiber.Map{"type": "string", "nullable": true},
						"receiptFileKey": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"DisbursementRequest": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":              fiber.Map{"type": "string"},
						"budgetPlanId":    fiber.Map{"type": "string"},
						"requesterUserId": fiber.Map{"type": "string"},
						"requesterName":   fiber.Map{"type": "string", "nullable": true},
						"title":           fiber.Map{"type": "string"},
						"amount":          fiber.Map{"type": "integer", "format": "int64"},
						"purpose":         fiber.Map{"type": "string"},
						"proposalFileKey": fiber.Map{"type": "string", "nullable": true},
						"status":          fiber.Map{"type": "string", "enum": []string{"PENDING", "APPROVED", "REJECTED", "DISBURSED"}},
						"approvedBy":      fiber.Map{"type": "string", "nullable": true},
						"disbursedAt":     fiber.Map{"type": "string", "nullable": true},
					},
				},
				"DisbursementRequestInput": fiber.Map{
					"type":     "object",
					"required": []string{"budgetPlanId", "title", "amount", "purpose"},
					"properties": fiber.Map{
						"budgetPlanId":    fiber.Map{"type": "string"},
						"title":           fiber.Map{"type": "string"},
						"amount":          fiber.Map{"type": "integer", "format": "int64", "minimum": 1},
						"purpose":         fiber.Map{"type": "string"},
						"proposalFileKey": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"DisbursementApproveInput": fiber.Map{
					"type":     "object",
					"required": []string{"status"},
					"properties": fiber.Map{
						"status": fiber.Map{"type": "string", "enum": []string{"APPROVED", "REJECTED"}},
					},
				},
				"BKURow": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"transactionDate": fiber.Map{"type": "string", "format": "date"},
						"receiptNumber":   fiber.Map{"type": "string"},
						"fundSource":      fiber.Map{"type": "string"},
						"accountCode":     fiber.Map{"type": "string"},
						"description":     fiber.Map{"type": "string"},
						"income":          fiber.Map{"type": "integer", "format": "int64"},
						"expense":         fiber.Map{"type": "integer", "format": "int64"},
						"runningBalance":  fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"CreateStudentInput": fiber.Map{
					"type":     "object",
					"required": []string{"userId", "nis", "gender"},
					"properties": fiber.Map{
						"userId":         fiber.Map{"type": "string"},
						"nis":            fiber.Map{"type": "string"},
						"nisn":           fiber.Map{"type": "string", "nullable": true},
						"gender":         fiber.Map{"type": "string", "enum": []string{"L", "P"}},
						"currentClassId": fiber.Map{"type": "string", "nullable": true},
						"enrollmentYear": fiber.Map{"type": "integer", "nullable": true},
					},
				},
				"CreateStaffInput": fiber.Map{
					"type":     "object",
					"required": []string{"userId", "employmentStatus"},
					"properties": fiber.Map{
						"userId":           fiber.Map{"type": "string"},
						"nip":              fiber.Map{"type": "string", "nullable": true},
						"nuptk":            fiber.Map{"type": "string", "nullable": true},
						"employmentStatus": fiber.Map{"type": "string", "enum": []string{"PNS", "PPPK", "HONORER", "KONTRAK"}},
						"positionTitle":    fiber.Map{"type": "string", "nullable": true},
						"phone":            fiber.Map{"type": "string", "nullable": true},
					},
				},
				"StudentMutation": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":                        fiber.Map{"type": "string"},
						"studentProfileId":          fiber.Map{"type": "string"},
						"studentName":               fiber.Map{"type": "string", "nullable": true},
						"mutationType":              fiber.Map{"type": "string", "enum": []string{"IN", "OUT", "GRADUATED", "DROPOUT"}},
						"mutationDate":              fiber.Map{"type": "string", "format": "date"},
						"originOrDestinationSchool": fiber.Map{"type": "string", "nullable": true},
						"reason":                    fiber.Map{"type": "string", "nullable": true},
						"letterId":                  fiber.Map{"type": "string", "nullable": true},
						"recordedBy":                fiber.Map{"type": "string", "nullable": true},
						"newStudentStatus":          fiber.Map{"type": "string", "nullable": true},
					},
				},
				"StudentMutationInput": fiber.Map{
					"type":     "object",
					"required": []string{"studentProfileId", "mutationType"},
					"properties": fiber.Map{
						"studentProfileId":          fiber.Map{"type": "string"},
						"mutationType":              fiber.Map{"type": "string", "enum": []string{"IN", "OUT", "GRADUATED", "DROPOUT"}},
						"mutationDate":              fiber.Map{"type": "string", "format": "date"},
						"originOrDestinationSchool": fiber.Map{"type": "string", "nullable": true},
						"reason":                    fiber.Map{"type": "string", "nullable": true},
						"letterId":                  fiber.Map{"type": "string", "nullable": true},
					},
				},
				"IncomingLetter": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"agendaNumber": fiber.Map{"type": "string"},
						"letterNumber": fiber.Map{"type": "string"},
						"sender":       fiber.Map{"type": "string"},
						"subject":      fiber.Map{"type": "string"},
						"receivedDate": fiber.Map{"type": "string", "format": "date"},
						"letterDate":   fiber.Map{"type": "string", "format": "date", "nullable": true},
						"urgency":      fiber.Map{"type": "string", "enum": []string{"NORMAL", "URGENT", "CONFIDENTIAL"}},
						"fileKey":      fiber.Map{"type": "string", "nullable": true},
						"status":       fiber.Map{"type": "string", "enum": []string{"RECEIVED", "DISPOSED", "ARCHIVED"}},
						"recordedBy":   fiber.Map{"type": "string", "nullable": true},
					},
				},
				"IncomingLetterInput": fiber.Map{
					"type":     "object",
					"required": []string{"agendaNumber", "letterNumber", "sender", "subject"},
					"properties": fiber.Map{
						"agendaNumber": fiber.Map{"type": "string"},
						"letterNumber": fiber.Map{"type": "string"},
						"sender":       fiber.Map{"type": "string"},
						"subject":      fiber.Map{"type": "string"},
						"receivedDate": fiber.Map{"type": "string", "format": "date"},
						"letterDate":   fiber.Map{"type": "string", "format": "date", "nullable": true},
						"urgency":      fiber.Map{"type": "string", "enum": []string{"NORMAL", "URGENT", "CONFIDENTIAL"}},
						"fileKey":      fiber.Map{"type": "string", "nullable": true},
					},
				},
				"IncomingLetterUpdateInput": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"letterNumber": fiber.Map{"type": "string"},
						"sender":       fiber.Map{"type": "string"},
						"subject":      fiber.Map{"type": "string"},
						"urgency":      fiber.Map{"type": "string", "enum": []string{"NORMAL", "URGENT", "CONFIDENTIAL"}},
						"fileKey":      fiber.Map{"type": "string", "nullable": true},
						"status":       fiber.Map{"type": "string", "enum": []string{"RECEIVED", "DISPOSED", "ARCHIVED"}},
					},
				},
				"LetterDisposition": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":               fiber.Map{"type": "string"},
						"incomingLetterId": fiber.Map{"type": "string"},
						"fromUserId":       fiber.Map{"type": "string"},
						"toUserId":         fiber.Map{"type": "string"},
						"toUserName":       fiber.Map{"type": "string", "nullable": true},
						"instruction":      fiber.Map{"type": "string"},
						"dueDate":          fiber.Map{"type": "string", "format": "date", "nullable": true},
						"status":           fiber.Map{"type": "string", "enum": []string{"PENDING", "IN_PROGRESS", "COMPLETED"}},
						"completedAt":      fiber.Map{"type": "string", "nullable": true},
					},
				},
				"LetterDispositionInput": fiber.Map{
					"type":     "object",
					"required": []string{"toUserId", "instruction"},
					"properties": fiber.Map{
						"toUserId":    fiber.Map{"type": "string"},
						"instruction": fiber.Map{"type": "string"},
						"dueDate":     fiber.Map{"type": "string", "format": "date", "nullable": true},
					},
				},
				"DispositionStatusUpdateInput": fiber.Map{
					"type":     "object",
					"required": []string{"status"},
					"properties": fiber.Map{
						"status": fiber.Map{"type": "string", "enum": []string{"PENDING", "IN_PROGRESS", "COMPLETED"}},
					},
				},
				"StudentAffairsOverview": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"attendanceToday":           refSchema("AttendanceSummary"),
						"pendingLeaveRequests":      fiber.Map{"type": "integer", "format": "int64"},
						"activeWatchlistStudents":   fiber.Map{"type": "integer", "format": "int64"},
						"openCounselingReferrals":   fiber.Map{"type": "integer", "format": "int64"},
						"totalAchievementsThisYear": fiber.Map{"type": "integer", "format": "int64"},
						"upcomingEventsCount":       fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"DisciplineWatchlistItem": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"studentProfileId":     fiber.Map{"type": "string"},
						"studentName":          fiber.Map{"type": "string"},
						"nis":                  fiber.Map{"type": "string"},
						"className":            fiber.Map{"type": "string", "nullable": true},
						"violationCount":       fiber.Map{"type": "integer", "format": "int64"},
						"totalViolationPoints": fiber.Map{"type": "integer", "format": "int64"},
						"lastActionType":       fiber.Map{"type": "string", "nullable": true},
						"lastActionStatus":     fiber.Map{"type": "string", "nullable": true},
					},
				},
				"DisciplineAction": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":                 fiber.Map{"type": "string"},
						"studentProfileId":   fiber.Map{"type": "string"},
						"studentName":        fiber.Map{"type": "string", "nullable": true},
						"actionType":         fiber.Map{"type": "string", "enum": []string{"SP1", "SP2", "SP3", "PARENT_CALL", "SUSPENSION"}},
						"totalPointsAtIssue": fiber.Map{"type": "integer"},
						"reason":             fiber.Map{"type": "string"},
						"scheduledDate":      fiber.Map{"type": "string", "nullable": true},
						"status":             fiber.Map{"type": "string", "enum": []string{"ISSUED", "DELIVERED", "RESOLVED"}},
						"resolutionNotes":    fiber.Map{"type": "string", "nullable": true},
						"issuedBy":           fiber.Map{"type": "string", "nullable": true},
					},
				},
				"DisciplineActionInput": fiber.Map{
					"type":     "object",
					"required": []string{"studentProfileId", "actionType", "reason"},
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"actionType":       fiber.Map{"type": "string", "enum": []string{"SP1", "SP2", "SP3", "PARENT_CALL", "SUSPENSION"}},
						"reason":           fiber.Map{"type": "string"},
						"scheduledDate":    fiber.Map{"type": "string", "format": "date", "nullable": true},
					},
				},
				"DisciplineActionUpdateInput": fiber.Map{
					"type":     "object",
					"required": []string{"status"},
					"properties": fiber.Map{
						"status":          fiber.Map{"type": "string", "enum": []string{"ISSUED", "DELIVERED", "RESOLVED"}},
						"resolutionNotes": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"ExtracurricularAttendance": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":                fiber.Map{"type": "string"},
						"extracurricularId": fiber.Map{"type": "string"},
						"studentProfileId":  fiber.Map{"type": "string"},
						"studentName":       fiber.Map{"type": "string", "nullable": true},
						"sessionDate":       fiber.Map{"type": "string", "format": "date"},
						"status":            fiber.Map{"type": "string", "enum": []string{"PRESENT", "SICK", "PERMISSION", "ABSENT"}},
						"notes":             fiber.Map{"type": "string", "nullable": true},
					},
				},
				"ExtracurricularAttendanceBatchInput": fiber.Map{
					"type":     "object",
					"required": []string{"sessionDate", "items"},
					"properties": fiber.Map{
						"sessionDate": fiber.Map{"type": "string", "format": "date"},
						"items": fiber.Map{
							"type": "array",
							"items": fiber.Map{
								"type":     "object",
								"required": []string{"studentProfileId", "status"},
								"properties": fiber.Map{
									"studentProfileId": fiber.Map{"type": "string"},
									"status":           fiber.Map{"type": "string", "enum": []string{"PRESENT", "SICK", "PERMISSION", "ABSENT"}},
									"notes":            fiber.Map{"type": "string", "nullable": true},
								},
							},
						},
					},
				},
				"ExtracurricularGrade": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":                fiber.Map{"type": "string"},
						"extracurricularId": fiber.Map{"type": "string"},
						"studentProfileId":  fiber.Map{"type": "string"},
						"studentName":       fiber.Map{"type": "string", "nullable": true},
						"academicYear":      fiber.Map{"type": "string"},
						"semester":          fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"predicate":         fiber.Map{"type": "string", "enum": []string{"A", "B", "C", "D"}},
						"description":       fiber.Map{"type": "string"},
					},
				},
				"ExtracurricularGradeBatchInput": fiber.Map{
					"type":     "object",
					"required": []string{"academicYear", "semester", "items"},
					"properties": fiber.Map{
						"academicYear": fiber.Map{"type": "string", "example": "2026/2027"},
						"semester":     fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"items": fiber.Map{
							"type": "array",
							"items": fiber.Map{
								"type":     "object",
								"required": []string{"studentProfileId", "predicate", "description"},
								"properties": fiber.Map{
									"studentProfileId": fiber.Map{"type": "string"},
									"predicate":        fiber.Map{"type": "string", "enum": []string{"A", "B", "C", "D"}},
									"description":      fiber.Map{"type": "string"},
								},
							},
						},
					},
				},
				"StudentEvent": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":              fiber.Map{"type": "string"},
						"title":           fiber.Map{"type": "string"},
						"organizer":       fiber.Map{"type": "string", "enum": []string{"OSIS", "MPK", "PASKIBRA", "PRAMUKA", "SCHOOL"}},
						"eventDate":       fiber.Map{"type": "string", "format": "date"},
						"endDate":         fiber.Map{"type": "string", "format": "date", "nullable": true},
						"location":        fiber.Map{"type": "string", "nullable": true},
						"budgetEstimate":  fiber.Map{"type": "integer", "format": "int64"},
						"proposalFileKey": fiber.Map{"type": "string", "nullable": true},
						"status":          fiber.Map{"type": "string", "enum": []string{"PROPOSED", "APPROVED", "ONGOING", "COMPLETED", "CANCELLED"}},
						"createdBy":       fiber.Map{"type": "string", "nullable": true},
					},
				},
				"StudentEventInput": fiber.Map{
					"type":     "object",
					"required": []string{"title", "organizer", "eventDate"},
					"properties": fiber.Map{
						"title":           fiber.Map{"type": "string"},
						"organizer":       fiber.Map{"type": "string", "enum": []string{"OSIS", "MPK", "PASKIBRA", "PRAMUKA", "SCHOOL"}},
						"eventDate":       fiber.Map{"type": "string", "format": "date"},
						"endDate":         fiber.Map{"type": "string", "format": "date", "nullable": true},
						"location":        fiber.Map{"type": "string", "nullable": true},
						"budgetEstimate":  fiber.Map{"type": "integer", "format": "int64"},
						"proposalFileKey": fiber.Map{"type": "string", "nullable": true},
						"status":          fiber.Map{"type": "string", "enum": []string{"PROPOSED", "APPROVED", "ONGOING", "COMPLETED", "CANCELLED"}},
					},
				},
				"StudentEventUpdateInput": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"title":           fiber.Map{"type": "string"},
						"organizer":       fiber.Map{"type": "string", "enum": []string{"OSIS", "MPK", "PASKIBRA", "PRAMUKA", "SCHOOL"}},
						"eventDate":       fiber.Map{"type": "string", "format": "date"},
						"endDate":         fiber.Map{"type": "string", "format": "date", "nullable": true},
						"location":        fiber.Map{"type": "string", "nullable": true},
						"budgetEstimate":  fiber.Map{"type": "integer", "format": "int64"},
						"proposalFileKey": fiber.Map{"type": "string", "nullable": true},
						"status":          fiber.Map{"type": "string", "enum": []string{"PROPOSED", "APPROVED", "ONGOING", "COMPLETED", "CANCELLED"}},
					},
				},
				"CurriculumOverview": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"totalSchedules":              fiber.Map{"type": "integer", "format": "int64"},
						"teachingDocsPending":         fiber.Map{"type": "integer", "format": "int64"},
						"teachingDocsApproved":        fiber.Map{"type": "integer", "format": "int64"},
						"reportCardsPublishedPercent": fiber.Map{"type": "number"},
						"teacherAbsencesToday":        fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"TeachingAssignment": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"academicYear": fiber.Map{"type": "string"},
						"semester":     fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"teacherId":    fiber.Map{"type": "string"},
						"teacherName":  fiber.Map{"type": "string", "nullable": true},
						"subjectId":    fiber.Map{"type": "string"},
						"subjectName":  fiber.Map{"type": "string", "nullable": true},
						"classId":      fiber.Map{"type": "string"},
						"className":    fiber.Map{"type": "string", "nullable": true},
						"weeklyHours":  fiber.Map{"type": "integer", "minimum": 1},
					},
				},
				"TeachingAssignmentInput": fiber.Map{
					"type":     "object",
					"required": []string{"academicYear", "semester", "teacherId", "subjectId", "classId", "weeklyHours"},
					"properties": fiber.Map{
						"academicYear": fiber.Map{"type": "string", "example": "2026/2027"},
						"semester":     fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"teacherId":    fiber.Map{"type": "string"},
						"subjectId":    fiber.Map{"type": "string"},
						"classId":      fiber.Map{"type": "string"},
						"weeklyHours":  fiber.Map{"type": "integer", "minimum": 1},
					},
				},
				"TeachingAssignmentUpdateInput": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"teacherId":   fiber.Map{"type": "string"},
						"weeklyHours": fiber.Map{"type": "integer", "minimum": 1},
					},
				},
				"TeacherWorkloadSummary": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"teacherId":        fiber.Map{"type": "string"},
						"teacherName":      fiber.Map{"type": "string"},
						"totalWeeklyHours": fiber.Map{"type": "integer", "format": "int64"},
						"totalClasses":     fiber.Map{"type": "integer", "format": "int64"},
						"meetsMin24Hours":  fiber.Map{"type": "boolean"},
					},
				},
				"ExamSchedule": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":                 fiber.Map{"type": "string"},
						"academicYear":       fiber.Map{"type": "string"},
						"semester":           fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"examType":           fiber.Map{"type": "string", "enum": []string{"PTS", "UTS", "PAS", "PAT", "UAS"}},
						"gradeLevel":         fiber.Map{"type": "integer", "enum": []int{7, 8, 9}},
						"subjectId":          fiber.Map{"type": "string"},
						"subjectName":        fiber.Map{"type": "string", "nullable": true},
						"examDate":           fiber.Map{"type": "string", "format": "date"},
						"startTime":          fiber.Map{"type": "string"},
						"endTime":            fiber.Map{"type": "string"},
						"roomName":           fiber.Map{"type": "string", "nullable": true},
						"proctorTeacherId":   fiber.Map{"type": "string", "nullable": true},
						"proctorTeacherName": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"ExamScheduleInput": fiber.Map{
					"type":     "object",
					"required": []string{"academicYear", "semester", "examType", "gradeLevel", "subjectId", "examDate", "startTime", "endTime"},
					"properties": fiber.Map{
						"academicYear":     fiber.Map{"type": "string", "example": "2026/2027"},
						"semester":         fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"examType":         fiber.Map{"type": "string", "enum": []string{"PTS", "UTS", "PAS", "PAT", "UAS"}},
						"gradeLevel":       fiber.Map{"type": "integer", "enum": []int{7, 8, 9}},
						"subjectId":        fiber.Map{"type": "string"},
						"examDate":         fiber.Map{"type": "string", "format": "date"},
						"startTime":        fiber.Map{"type": "string", "example": "07:30"},
						"endTime":          fiber.Map{"type": "string", "example": "09:30"},
						"roomName":         fiber.Map{"type": "string", "nullable": true},
						"proctorTeacherId": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"ExamScheduleUpdateInput": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"examDate":         fiber.Map{"type": "string", "format": "date"},
						"startTime":        fiber.Map{"type": "string"},
						"endTime":          fiber.Map{"type": "string"},
						"roomName":         fiber.Map{"type": "string", "nullable": true},
						"proctorTeacherId": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"ReportCardsPublishInput": fiber.Map{
					"type":     "object",
					"required": []string{"academicYear", "semester"},
					"properties": fiber.Map{
						"academicYear": fiber.Map{"type": "string", "example": "2026/2027"},
						"semester":     fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"classId":      fiber.Map{"type": "string", "nullable": true},
					},
				},
				"ReportCardGeneratePDFInput": fiber.Map{
					"type":     "object",
					"required": []string{"semester"},
					"properties": fiber.Map{
						"studentId":    fiber.Map{"type": "string", "nullable": true},
						"classId":      fiber.Map{"type": "string", "nullable": true},
						"academicYear": fiber.Map{"type": "string", "example": "2026/2027"},
						"semester":     fiber.Map{"type": "integer", "enum": []int{1, 2}},
					},
				},
				"JournalComplianceRow": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"teacherId":         fiber.Map{"type": "string"},
						"teacherName":       fiber.Map{"type": "string"},
						"expectedSchedules": fiber.Map{"type": "integer", "format": "int64"},
						"filledJournals":    fiber.Map{"type": "integer", "format": "int64"},
						"compliancePercent": fiber.Map{"type": "number"},
					},
				},
				"DutyTeacherSchedule": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":            fiber.Map{"type": "string"},
						"academicYear":  fiber.Map{"type": "string"},
						"semester":      fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"dayOfWeek":     fiber.Map{"type": "integer", "minimum": 1, "maximum": 6},
						"teacherId":     fiber.Map{"type": "string"},
						"teacherName":   fiber.Map{"type": "string", "nullable": true},
						"isCoordinator": fiber.Map{"type": "boolean"},
					},
				},
				"DutyTeacherScheduleInput": fiber.Map{
					"type":     "object",
					"required": []string{"academicYear", "semester", "dayOfWeek", "teacherId"},
					"properties": fiber.Map{
						"academicYear":  fiber.Map{"type": "string", "example": "2026/2027"},
						"semester":      fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"dayOfWeek":     fiber.Map{"type": "integer", "minimum": 1, "maximum": 6},
						"teacherId":     fiber.Map{"type": "string"},
						"isCoordinator": fiber.Map{"type": "boolean"},
					},
				},
				"TeacherAbsence": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":                  fiber.Map{"type": "string"},
						"absenceDate":         fiber.Map{"type": "string", "format": "date"},
						"teacherId":           fiber.Map{"type": "string"},
						"teacherName":         fiber.Map{"type": "string", "nullable": true},
						"scheduleId":          fiber.Map{"type": "string", "nullable": true},
						"reason":              fiber.Map{"type": "string", "enum": []string{"SICK", "PERMISSION", "DUTY", "UNKNOWN"}},
						"substituteTeacherId": fiber.Map{"type": "string", "nullable": true},
						"taskNotes":           fiber.Map{"type": "string", "nullable": true},
						"recordedBy":          fiber.Map{"type": "string", "nullable": true},
					},
				},
				"TeacherAbsenceInput": fiber.Map{
					"type":     "object",
					"required": []string{"teacherId", "reason"},
					"properties": fiber.Map{
						"absenceDate":         fiber.Map{"type": "string", "format": "date"},
						"teacherId":           fiber.Map{"type": "string"},
						"scheduleId":          fiber.Map{"type": "string", "nullable": true},
						"reason":              fiber.Map{"type": "string", "enum": []string{"SICK", "PERMISSION", "DUTY", "UNKNOWN"}},
						"substituteTeacherId": fiber.Map{"type": "string", "nullable": true},
						"taskNotes":           fiber.Map{"type": "string", "nullable": true},
					},
				},
				"TeacherAbsenceUpdateInput": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"reason":              fiber.Map{"type": "string", "enum": []string{"SICK", "PERMISSION", "DUTY", "UNKNOWN"}},
						"substituteTeacherId": fiber.Map{"type": "string", "nullable": true},
						"taskNotes":           fiber.Map{"type": "string", "nullable": true},
					},
				},
				"StudentGatePass": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":               fiber.Map{"type": "string"},
						"passDate":         fiber.Map{"type": "string", "format": "date"},
						"studentProfileId": fiber.Map{"type": "string"},
						"studentName":      fiber.Map{"type": "string", "nullable": true},
						"passType":         fiber.Map{"type": "string", "enum": []string{"LATE_ENTRY", "EARLY_LEAVE"}},
						"passTime":         fiber.Map{"type": "string"},
						"reason":           fiber.Map{"type": "string"},
						"pickedUpBy":       fiber.Map{"type": "string", "nullable": true},
						"recordedBy":       fiber.Map{"type": "string", "nullable": true},
					},
				},
				"StudentGatePassInput": fiber.Map{
					"type":     "object",
					"required": []string{"studentProfileId", "passType", "passTime", "reason"},
					"properties": fiber.Map{
						"passDate":         fiber.Map{"type": "string", "format": "date"},
						"studentProfileId": fiber.Map{"type": "string"},
						"passType":         fiber.Map{"type": "string", "enum": []string{"LATE_ENTRY", "EARLY_LEAVE"}},
						"passTime":         fiber.Map{"type": "string", "example": "07:25"},
						"reason":           fiber.Map{"type": "string"},
						"pickedUpBy":       fiber.Map{"type": "string", "nullable": true},
					},
				},
				"DutyLog": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":            fiber.Map{"type": "string"},
						"logDate":       fiber.Map{"type": "string", "format": "date"},
						"category":      fiber.Map{"type": "string", "enum": []string{"INCIDENT", "VISITOR", "FACILITY", "GENERAL"}},
						"visitorName":   fiber.Map{"type": "string", "nullable": true},
						"visitorOrigin": fiber.Map{"type": "string", "nullable": true},
						"description":   fiber.Map{"type": "string"},
						"recordedBy":    fiber.Map{"type": "string", "nullable": true},
					},
				},
				"DutyLogInput": fiber.Map{
					"type":     "object",
					"required": []string{"category", "description"},
					"properties": fiber.Map{
						"logDate":       fiber.Map{"type": "string", "format": "date"},
						"category":      fiber.Map{"type": "string", "enum": []string{"INCIDENT", "VISITOR", "FACILITY", "GENERAL"}},
						"visitorName":   fiber.Map{"type": "string", "nullable": true},
						"visitorOrigin": fiber.Map{"type": "string", "nullable": true},
						"description":   fiber.Map{"type": "string"},
					},
				},
				"DutyTeacherTodaySummary": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"date":            fiber.Map{"type": "string", "format": "date"},
						"dayOfWeek":       fiber.Map{"type": "integer"},
						"dutyTeachers":    arrayRefSchema("DutyTeacherSchedule"),
						"teacherAbsences": arrayRefSchema("TeacherAbsence"),
						"gatePasses":      arrayRefSchema("StudentGatePass"),
						"logs":            arrayRefSchema("DutyLog"),
					},
				},
				"TeacherCounselingReferralInput": fiber.Map{
					"type":     "object",
					"required": []string{"studentProfileId", "reason"},
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"reason":           fiber.Map{"type": "string"},
						"urgency":          fiber.Map{"type": "string", "enum": []string{"LOW", "MEDIUM", "HIGH"}, "default": "MEDIUM"},
					},
				},
				"TeacherProfile": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"userId":           fiber.Map{"type": "string"},
						"nip":              fiber.Map{"type": "string", "nullable": true},
						"nuptk":            fiber.Map{"type": "string", "nullable": true},
						"fullName":         fiber.Map{"type": "string"},
						"positionTitle":    fiber.Map{"type": "string", "nullable": true},
						"employmentStatus": fiber.Map{"type": "string"},
						"totalClasses":     fiber.Map{"type": "integer", "format": "int64"},
						"totalSubjects":    fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"TeacherClassAssignment": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"classId":      fiber.Map{"type": "string"},
						"className":    fiber.Map{"type": "string"},
						"subjectId":    fiber.Map{"type": "string"},
						"subjectName":  fiber.Map{"type": "string"},
						"academicYear": fiber.Map{"type": "string"},
						"semester":     fiber.Map{"type": "integer"},
					},
				},
				"TeacherTeachingDoc": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"teacherId":    fiber.Map{"type": "string"},
						"subjectId":    fiber.Map{"type": "string"},
						"gradeLevel":   fiber.Map{"type": "integer"},
						"academicYear": fiber.Map{"type": "string"},
						"semester":     fiber.Map{"type": "integer"},
						"docType":      fiber.Map{"type": "string"},
						"title":        fiber.Map{"type": "string"},
						"fileKey":      fiber.Map{"type": "string"},
						"status":       fiber.Map{"type": "string", "enum": []string{"SUBMITTED", "APPROVED", "REJECTED"}},
						"reviewedAt":   fiber.Map{"type": "string", "nullable": true},
					},
				},
				"TeacherTeachingDocUpdateInput": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"title":   fiber.Map{"type": "string"},
						"docType": fiber.Map{"type": "string"},
						"fileKey": fiber.Map{"type": "string"},
					},
				},
				"ClassAttendanceEntry": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"nis":              fiber.Map{"type": "string"},
						"fullName":         fiber.Map{"type": "string"},
						"date":             fiber.Map{"type": "string"},
						"status":           fiber.Map{"type": "string"},
						"notes":            fiber.Map{"type": "string", "nullable": true},
						"source":           fiber.Map{"type": "string"},
					},
				},
				"BatchAttendanceItem": fiber.Map{
					"type":     "object",
					"required": []string{"studentProfileId", "status"},
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"status":           fiber.Map{"type": "string", "enum": []string{"PRESENT", "LATE", "SICK", "PERMISSION", "ABSENT"}},
						"notes":            fiber.Map{"type": "string", "nullable": true},
					},
				},
				"BatchAttendanceRequest": fiber.Map{
					"type":     "object",
					"required": []string{"classId", "date", "items"},
					"properties": fiber.Map{
						"classId": fiber.Map{"type": "string"},
						"date":    fiber.Map{"type": "string", "format": "date"},
						"items":   fiber.Map{"type": "array", "maxItems": 60, "items": refSchema("BatchAttendanceItem")},
					},
				},
				"StudentProfile": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"studentProfileId":     fiber.Map{"type": "string"},
						"nis":                  fiber.Map{"type": "string"},
						"nisn":                 fiber.Map{"type": "string", "nullable": true},
						"fullName":             fiber.Map{"type": "string"},
						"gender":               fiber.Map{"type": "string"},
						"classId":              fiber.Map{"type": "string", "nullable": true},
						"className":            fiber.Map{"type": "string", "nullable": true},
						"academicYear":         fiber.Map{"type": "string", "nullable": true},
						"homeroomTeacherName":  fiber.Map{"type": "string", "nullable": true},
						"homeroomTeacherEmail": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"ChildProfile": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"studentProfileId":     fiber.Map{"type": "string"},
						"nis":                  fiber.Map{"type": "string"},
						"nisn":                 fiber.Map{"type": "string", "nullable": true},
						"fullName":             fiber.Map{"type": "string"},
						"classId":              fiber.Map{"type": "string", "nullable": true},
						"className":            fiber.Map{"type": "string", "nullable": true},
						"academicYear":         fiber.Map{"type": "string", "nullable": true},
						"homeroomTeacherName":  fiber.Map{"type": "string", "nullable": true},
						"homeroomTeacherEmail": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"ChildExtracurricular": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"name":         fiber.Map{"type": "string"},
						"schedule":     fiber.Map{"type": "string", "nullable": true},
						"academicYear": fiber.Map{"type": "string"},
						"role":         fiber.Map{"type": "string"},
					},
				},
				"AvailableExtracurricular": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":       fiber.Map{"type": "string"},
						"name":     fiber.Map{"type": "string"},
						"schedule": fiber.Map{"type": "string", "nullable": true},
						"isJoined": fiber.Map{"type": "boolean"},
					},
				},
				"StudentExtracurricularRegisterInput": fiber.Map{
					"type":     "object",
					"required": []string{"extracurricularId", "academicYear"},
					"properties": fiber.Map{
						"extracurricularId": fiber.Map{"type": "string"},
						"academicYear":      fiber.Map{"type": "string", "example": "2026/2027"},
					},
				},
				"StudentExtracurricularUnregisterResult": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"extracurricularId": fiber.Map{"type": "string"},
						"unregistered":      fiber.Map{"type": "boolean"},
					},
				},
				"ChildEWSStatus": fiber.Map{
					"type":        "object",
					"description": "Status peringatan dini ringkas anak tanpa data sensitif counseling_logs.",
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"riskLevel":        fiber.Map{"type": "string", "enum": []string{"LOW", "MEDIUM", "HIGH"}},
						"absentDays30d":    fiber.Map{"type": "integer", "format": "int64"},
						"violationPoints":  fiber.Map{"type": "integer", "format": "int64"},
						"referrals":        arrayRefSchema("CounselingReferral"),
					},
				},
				"ExamGradeRow": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"studentName":      fiber.Map{"type": "string"},
						"nis":              fiber.Map{"type": "string"},
						"subjectId":        fiber.Map{"type": "string"},
						"subjectName":      fiber.Map{"type": "string"},
						"classId":          fiber.Map{"type": "string"},
						"className":        fiber.Map{"type": "string"},
						"academicYear":     fiber.Map{"type": "string"},
						"semester":         fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"examType":         fiber.Map{"type": "string", "enum": []string{"PTS", "UTS", "PAS", "PAT", "UAS", "TUGAS"}},
						"score":            fiber.Map{"type": "number", "minimum": 0, "maximum": 100},
						"notes":            fiber.Map{"type": "string", "nullable": true},
					},
				},
				"MoodleGradeSyncRequest": fiber.Map{
					"type":     "object",
					"required": []string{"classId", "subjectId", "academicYear", "semester", "examType"},
					"properties": fiber.Map{
						"classId":      fiber.Map{"type": "string"},
						"subjectId":    fiber.Map{"type": "string"},
						"academicYear": fiber.Map{"type": "string", "example": "2026/2027"},
						"semester":     fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"examType":     fiber.Map{"type": "string", "enum": []string{"PTS", "UTS", "PAS", "PAT", "UAS", "TUGAS"}},
					},
				},
				"AttendanceReportRow": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"studentProfileId": fiber.Map{"type": "string"},
						"nis":              fiber.Map{"type": "string"},
						"studentName":      fiber.Map{"type": "string"},
						"className":        fiber.Map{"type": "string"},
						"present":          fiber.Map{"type": "integer", "format": "int64"},
						"late":             fiber.Map{"type": "integer", "format": "int64"},
						"sick":             fiber.Map{"type": "integer", "format": "int64"},
						"permission":       fiber.Map{"type": "integer", "format": "int64"},
						"absent":           fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"HeroBanner": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"title":        fiber.Map{"type": "string"},
						"subtitle":     fiber.Map{"type": "string", "nullable": true},
						"imageKey":     fiber.Map{"type": "string"},
						"ctaLabel":     fiber.Map{"type": "string", "nullable": true},
						"ctaUrl":       fiber.Map{"type": "string", "nullable": true},
						"displayOrder": fiber.Map{"type": "integer"},
					},
				},
				"ArticleSummary": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":            fiber.Map{"type": "string"},
						"slug":          fiber.Map{"type": "string"},
						"title":         fiber.Map{"type": "string"},
						"excerpt":       fiber.Map{"type": "string", "nullable": true},
						"coverImageKey": fiber.Map{"type": "string", "nullable": true},
						"category":      fiber.Map{"type": "string"},
						"publishedAt":   fiber.Map{"type": "string", "format": "date-time", "nullable": true},
					},
				},
				"ArticleDetail": fiber.Map{
					"allOf": []fiber.Map{
						refSchema("ArticleSummary"),
						{"type": "object", "properties": fiber.Map{"content": fiber.Map{"type": "string"}, "status": fiber.Map{"type": "string"}}},
					},
				},
				"Announcement": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":       fiber.Map{"type": "string"},
						"title":    fiber.Map{"type": "string"},
						"content":  fiber.Map{"type": "string"},
						"isPinned": fiber.Map{"type": "boolean"},
						"startsAt": fiber.Map{"type": "string", "format": "date-time"},
					},
				},
				"SchoolStats": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"activeStudents":   fiber.Map{"type": "integer", "format": "int64"},
						"totalStaff":       fiber.Map{"type": "integer", "format": "int64"},
						"totalClasses":     fiber.Map{"type": "integer", "format": "int64"},
						"extracurriculars": fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"PublicHome": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"banners":       arrayRefSchema("HeroBanner"),
						"stats":         refSchema("SchoolStats"),
						"latestNews":    arrayRefSchema("ArticleSummary"),
						"announcements": arrayRefSchema("Announcement"),
					},
					"required": []string{"banners", "stats", "latestNews", "announcements"},
				},
				"CreateArticleInput": fiber.Map{
					"type":     "object",
					"required": []string{"slug", "title", "content"},
					"properties": fiber.Map{
						"slug":          fiber.Map{"type": "string"},
						"title":         fiber.Map{"type": "string"},
						"excerpt":       fiber.Map{"type": "string", "nullable": true},
						"content":       fiber.Map{"type": "string"},
						"coverImageKey": fiber.Map{"type": "string", "nullable": true},
						"category":      fiber.Map{"type": "string", "example": "NEWS"},
						"status":        fiber.Map{"type": "string", "example": "DRAFT"},
					},
				},
				"CreateBannerInput": fiber.Map{
					"type":     "object",
					"required": []string{"title", "imageKey"},
					"properties": fiber.Map{
						"title":        fiber.Map{"type": "string"},
						"subtitle":     fiber.Map{"type": "string", "nullable": true},
						"imageKey":     fiber.Map{"type": "string"},
						"ctaLabel":     fiber.Map{"type": "string", "nullable": true},
						"ctaUrl":       fiber.Map{"type": "string", "nullable": true},
						"displayOrder": fiber.Map{"type": "integer"},
					},
				},
				"CreateAnnouncementInput": fiber.Map{
					"type":     "object",
					"required": []string{"title", "content"},
					"properties": fiber.Map{
						"title":          fiber.Map{"type": "string"},
						"content":        fiber.Map{"type": "string"},
						"targetAudience": fiber.Map{"type": "string", "example": "ALL"},
						"isPinned":       fiber.Map{"type": "boolean"},
					},
				},
				"AlumniRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":             fiber.Map{"type": "string"},
						"fullName":       fiber.Map{"type": "string"},
						"graduationYear": fiber.Map{"type": "integer"},
						"currentSchool":  fiber.Map{"type": "string", "nullable": true},
						"occupation":     fiber.Map{"type": "string", "nullable": true},
						"isVerified":     fiber.Map{"type": "boolean"},
					},
				},
				"PublicFeedbackInput": fiber.Map{
					"type":     "object",
					"required": []string{"senderName", "subject", "message"},
					"properties": fiber.Map{
						"senderName":  fiber.Map{"type": "string", "maxLength": 120},
						"senderEmail": fiber.Map{"type": "string", "nullable": true},
						"senderPhone": fiber.Map{"type": "string", "nullable": true},
						"category":    fiber.Map{"type": "string", "enum": []string{"SUGGESTION", "COMPLAINT", "QUESTION", "APPRECIATION"}},
						"subject":     fiber.Map{"type": "string", "maxLength": 200},
						"message":     fiber.Map{"type": "string", "maxLength": 2000},
					},
				},
				"PublicFeedbackRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":        fiber.Map{"type": "string"},
						"category":  fiber.Map{"type": "string"},
						"subject":   fiber.Map{"type": "string"},
						"status":    fiber.Map{"type": "string"},
						"createdAt": fiber.Map{"type": "string", "format": "date-time"},
					},
				},
				"StudentRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":        fiber.Map{"type": "string"},
						"nis":       fiber.Map{"type": "string"},
						"nisn":      fiber.Map{"type": "string", "nullable": true},
						"fullName":  fiber.Map{"type": "string"},
						"gender":    fiber.Map{"type": "string", "enum": []string{"L", "P"}},
						"className": fiber.Map{"type": "string", "nullable": true},
						"status":    fiber.Map{"type": "string"},
					},
				},
				"BulkStudentInput": fiber.Map{
					"type":     "object",
					"required": []string{"userId", "nis", "gender"},
					"properties": fiber.Map{
						"userId":         fiber.Map{"type": "string"},
						"nis":            fiber.Map{"type": "string"},
						"nisn":           fiber.Map{"type": "string", "nullable": true},
						"gender":         fiber.Map{"type": "string", "enum": []string{"L", "P"}},
						"currentClassId": fiber.Map{"type": "string", "nullable": true},
						"status":         fiber.Map{"type": "string"},
					},
				},
				"StaffRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":               fiber.Map{"type": "string"},
						"nip":              fiber.Map{"type": "string", "nullable": true},
						"nuptk":            fiber.Map{"type": "string", "nullable": true},
						"fullName":         fiber.Map{"type": "string"},
						"employmentStatus": fiber.Map{"type": "string"},
						"positionTitle":    fiber.Map{"type": "string", "nullable": true},
					},
				},
				"BulkStaffInput": fiber.Map{
					"type":     "object",
					"required": []string{"userId", "employmentStatus"},
					"properties": fiber.Map{
						"userId":           fiber.Map{"type": "string"},
						"nip":              fiber.Map{"type": "string", "nullable": true},
						"nuptk":            fiber.Map{"type": "string", "nullable": true},
						"employmentStatus": fiber.Map{"type": "string"},
						"positionTitle":    fiber.Map{"type": "string", "nullable": true},
					},
				},
				"LetterRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"letterNumber": fiber.Map{"type": "string"},
						"qrToken":      fiber.Map{"type": "string"},
						"category":     fiber.Map{"type": "string"},
						"subject":      fiber.Map{"type": "string"},
						"recipient":    fiber.Map{"type": "string", "nullable": true},
						"status":       fiber.Map{"type": "string"},
						"issuedAt":     fiber.Map{"type": "string", "format": "date-time", "nullable": true},
						"createdAt":    fiber.Map{"type": "string", "format": "date-time"},
					},
				},
				"CreateLetterInput": fiber.Map{
					"type":     "object",
					"required": []string{"category", "subject"},
					"properties": fiber.Map{
						"category":  fiber.Map{"type": "string"},
						"subject":   fiber.Map{"type": "string"},
						"recipient": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"LetterVerification": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"valid":        fiber.Map{"type": "boolean"},
						"letterNumber": fiber.Map{"type": "string"},
						"category":     fiber.Map{"type": "string"},
						"subject":      fiber.Map{"type": "string"},
						"status":       fiber.Map{"type": "string"},
						"issuedAt":     fiber.Map{"type": "string", "format": "date-time", "nullable": true},
					},
				},
				"AssetRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":        fiber.Map{"type": "string"},
						"assetCode": fiber.Map{"type": "string"},
						"name":      fiber.Map{"type": "string"},
						"category":  fiber.Map{"type": "string"},
						"location":  fiber.Map{"type": "string"},
						"condition": fiber.Map{"type": "string"},
						"notes":     fiber.Map{"type": "string", "nullable": true},
					},
				},
				"FacilityTicket": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":          fiber.Map{"type": "string"},
						"ticketCode":  fiber.Map{"type": "string"},
						"location":    fiber.Map{"type": "string"},
						"title":       fiber.Map{"type": "string"},
						"description": fiber.Map{"type": "string"},
						"priority":    fiber.Map{"type": "string"},
						"status":      fiber.Map{"type": "string"},
						"createdAt":   fiber.Map{"type": "string", "format": "date-time"},
					},
				},
				"CreateTicketInput": fiber.Map{
					"type":     "object",
					"required": []string{"location", "title", "description"},
					"properties": fiber.Map{
						"assetId":     fiber.Map{"type": "string", "nullable": true},
						"location":    fiber.Map{"type": "string"},
						"title":       fiber.Map{"type": "string"},
						"description": fiber.Map{"type": "string"},
						"priority":    fiber.Map{"type": "string", "example": "MEDIUM"},
					},
				},
				"RoomBooking": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":       fiber.Map{"type": "string"},
						"roomName": fiber.Map{"type": "string"},
						"purpose":  fiber.Map{"type": "string"},
						"startAt":  fiber.Map{"type": "string", "format": "date-time"},
						"endAt":    fiber.Map{"type": "string", "format": "date-time"},
						"status":   fiber.Map{"type": "string"},
					},
				},
				"CreateBookingInput": fiber.Map{
					"type":     "object",
					"required": []string{"roomName", "purpose", "startAt", "endAt"},
					"properties": fiber.Map{
						"roomName": fiber.Map{"type": "string"},
						"purpose":  fiber.Map{"type": "string"},
						"startAt":  fiber.Map{"type": "string", "format": "date-time"},
						"endAt":    fiber.Map{"type": "string", "format": "date-time"},
					},
				},
				"LabUsageLog": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":        fiber.Map{"type": "string"},
						"labName":   fiber.Map{"type": "string"},
						"teacherId": fiber.Map{"type": "string", "nullable": true},
						"classId":   fiber.Map{"type": "string", "nullable": true},
						"purpose":   fiber.Map{"type": "string"},
						"startedAt": fiber.Map{"type": "string", "format": "date-time"},
						"endedAt":   fiber.Map{"type": "string", "format": "date-time", "nullable": true},
						"notes":     fiber.Map{"type": "string", "nullable": true},
					},
				},
				"LibraryBook": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":              fiber.Map{"type": "string"},
						"isbn":            fiber.Map{"type": "string", "nullable": true},
						"title":           fiber.Map{"type": "string"},
						"author":          fiber.Map{"type": "string", "nullable": true},
						"category":        fiber.Map{"type": "string", "nullable": true},
						"shelfLocation":   fiber.Map{"type": "string", "nullable": true},
						"totalCopies":     fiber.Map{"type": "integer"},
						"availableCopies": fiber.Map{"type": "integer"},
					},
				},
				"CreateBookInput": fiber.Map{
					"type":     "object",
					"required": []string{"title", "totalCopies"},
					"properties": fiber.Map{
						"isbn":          fiber.Map{"type": "string", "nullable": true},
						"title":         fiber.Map{"type": "string"},
						"author":        fiber.Map{"type": "string", "nullable": true},
						"category":      fiber.Map{"type": "string", "nullable": true},
						"shelfLocation": fiber.Map{"type": "string", "nullable": true},
						"totalCopies":   fiber.Map{"type": "integer", "minimum": 1},
					},
				},
				"LibraryLoan": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":         fiber.Map{"type": "string"},
						"bookId":     fiber.Map{"type": "string"},
						"bookTitle":  fiber.Map{"type": "string"},
						"borrowedAt": fiber.Map{"type": "string", "format": "date-time"},
						"dueAt":      fiber.Map{"type": "string", "format": "date-time"},
						"returnedAt": fiber.Map{"type": "string", "format": "date-time", "nullable": true},
						"status":     fiber.Map{"type": "string"},
						"fineAmount": fiber.Map{"type": "integer"},
					},
				},
				"CreateLoanInput": fiber.Map{
					"type":     "object",
					"required": []string{"bookId", "borrowerUserId"},
					"properties": fiber.Map{
						"bookId":         fiber.Map{"type": "string"},
						"borrowerUserId": fiber.Map{"type": "string"},
						"dueAt":          fiber.Map{"type": "string", "format": "date-time"},
					},
				},
				"FileUploadResult": fiber.Map{
					"type":     "object",
					"required": []string{"objectKey", "mimeType", "fileSize"},
					"properties": fiber.Map{
						"objectKey": fiber.Map{"type": "string"},
						"mimeType":  fiber.Map{"type": "string", "example": "application/pdf"},
						"fileSize":  fiber.Map{"type": "integer", "format": "int64"},
					},
				},
				"AcademicYearRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":             fiber.Map{"type": "string"},
						"name":           fiber.Map{"type": "string", "example": "2026/2027"},
						"activeSemester": fiber.Map{"type": "integer", "enum": []int{1, 2}},
						"isActive":       fiber.Map{"type": "boolean"},
						"startDate":      fiber.Map{"type": "string", "format": "date", "nullable": true},
						"endDate":        fiber.Map{"type": "string", "format": "date", "nullable": true},
					},
				},
				"ClassRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":                fiber.Map{"type": "string"},
						"name":              fiber.Map{"type": "string", "example": "7A"},
						"gradeLevel":        fiber.Map{"type": "integer", "minimum": 7, "maximum": 9},
						"academicYear":      fiber.Map{"type": "string", "example": "2026/2027"},
						"homeroomTeacherId": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"SubjectRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":        fiber.Map{"type": "string"},
						"code":      fiber.Map{"type": "string", "example": "MTK"},
						"name":      fiber.Map{"type": "string", "example": "Matematika"},
						"groupName": fiber.Map{"type": "string", "nullable": true},
						"isActive":  fiber.Map{"type": "boolean"},
					},
				},
				"PromoteClassesInput": fiber.Map{
					"type":     "object",
					"required": []string{"sourceClassId"},
					"properties": fiber.Map{
						"sourceClassId": fiber.Map{"type": "string"},
						"targetClassId": fiber.Map{"type": "string"},
						"graduate":      fiber.Map{"type": "boolean"},
					},
				},
				"CalendarEvent": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"academicYear": fiber.Map{"type": "string"},
						"title":        fiber.Map{"type": "string"},
						"description":  fiber.Map{"type": "string", "nullable": true},
						"category":     fiber.Map{"type": "string", "enum": []string{"HOLIDAY", "EXAM", "SCHOOL_EVENT", "REPORT_CARD"}},
						"startDate":    fiber.Map{"type": "string", "format": "date"},
						"endDate":      fiber.Map{"type": "string", "format": "date"},
						"isSchoolDay":  fiber.Map{"type": "boolean"},
						"createdBy":    fiber.Map{"type": "string", "nullable": true},
						"createdAt":    fiber.Map{"type": "string", "format": "date-time"},
					},
				},
				"AttendanceEntry": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"date":   fiber.Map{"type": "string", "format": "date"},
						"status": fiber.Map{"type": "string"},
						"source": fiber.Map{"type": "string"},
						"notes":  fiber.Map{"type": "string", "nullable": true},
					},
				},
				"TeacherExamGradeRecord": fiber.Map{
					"allOf": []fiber.Map{
						refSchema("ExamGradeRow"),
						{"type": "object", "properties": fiber.Map{"id": fiber.Map{"type": "string"}}},
					},
				},
				"NotificationRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":         fiber.Map{"type": "string"},
						"userId":     fiber.Map{"type": "string"},
						"title":      fiber.Map{"type": "string"},
						"body":       fiber.Map{"type": "string"},
						"category":   fiber.Map{"type": "string", "enum": []string{"ATTENDANCE", "LEAVE", "GRADE", "ANNOUNCEMENT", "SYSTEM"}},
						"entityType": fiber.Map{"type": "string", "nullable": true},
						"entityId":   fiber.Map{"type": "string", "nullable": true},
						"isRead":     fiber.Map{"type": "boolean"},
						"readAt":     fiber.Map{"type": "string", "format": "date-time", "nullable": true},
						"createdAt":  fiber.Map{"type": "string", "format": "date-time"},
					},
				},
				"RoomRecord": fiber.Map{
					"type":     "object",
					"required": []string{"code", "name", "roomType"},
					"properties": fiber.Map{
						"id":       fiber.Map{"type": "string"},
						"code":     fiber.Map{"type": "string"},
						"name":     fiber.Map{"type": "string"},
						"roomType": fiber.Map{"type": "string", "enum": []string{"CLASSROOM", "LAB", "HALL", "OFFICE", "FIELD", "OTHER"}},
						"building": fiber.Map{"type": "string", "nullable": true},
						"capacity": fiber.Map{"type": "integer", "nullable": true},
						"isActive": fiber.Map{"type": "boolean"},
					},
				},
				"LookupClass": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":           fiber.Map{"type": "string"},
						"name":         fiber.Map{"type": "string"},
						"gradeLevel":   fiber.Map{"type": "integer"},
						"academicYear": fiber.Map{"type": "string"},
					},
				},
				"LookupSubject": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":        fiber.Map{"type": "string"},
						"code":      fiber.Map{"type": "string"},
						"name":      fiber.Map{"type": "string"},
						"groupName": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"LookupTeacher": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":       fiber.Map{"type": "string"},
						"userId":   fiber.Map{"type": "string"},
						"fullName": fiber.Map{"type": "string"},
						"nip":      fiber.Map{"type": "string", "nullable": true},
					},
				},
				"LookupStudent": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":        fiber.Map{"type": "string"},
						"nis":       fiber.Map{"type": "string"},
						"fullName":  fiber.Map{"type": "string"},
						"classId":   fiber.Map{"type": "string", "nullable": true},
						"className": fiber.Map{"type": "string", "nullable": true},
					},
				},
				"PermissionRecord": fiber.Map{
					"type": "object",
					"properties": fiber.Map{
						"id":          fiber.Map{"type": "string"},
						"code":        fiber.Map{"type": "string"},
						"module":      fiber.Map{"type": "string"},
						"name":        fiber.Map{"type": "string"},
						"description": fiber.Map{"type": "string", "nullable": true},
						"isSensitive": fiber.Map{"type": "boolean"},
					},
				},
				"CreateRoleInput": fiber.Map{
					"type":     "object",
					"required": []string{"code", "name"},
					"properties": fiber.Map{
						"code":          fiber.Map{"type": "string"},
						"name":          fiber.Map{"type": "string"},
						"description":   fiber.Map{"type": "string", "nullable": true},
						"permissionIds": fiber.Map{"type": "array", "items": fiber.Map{"type": "string"}},
					},
				},
				"UpdateRoleInput": fiber.Map{
					"type":     "object",
					"required": []string{"name"},
					"properties": fiber.Map{
						"name":        fiber.Map{"type": "string"},
						"description": fiber.Map{"type": "string", "nullable": true},
						"isActive":    fiber.Map{"type": "boolean", "nullable": true},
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

	// Tambahkan tags, gabungkan path parameters dengan query params yang sudah ada,
	// dan set security bearerAuth hanya jika operation belum memiliki security eksplisit.
	if paths, ok := spec["paths"].(fiber.Map); ok {
		for path, methodsRaw := range paths {
			tag := resolveSwaggerTag(path)
			pathParams := extractPathParams(path)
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
				if len(pathParams) > 0 {
					merged := make([]fiber.Map, 0, len(pathParams))
					merged = append(merged, pathParams...)
					if existing, hasExisting := operation["parameters"].([]fiber.Map); hasExisting {
						merged = append(merged, existing...)
					}
					operation["parameters"] = merged
				}
				if isPrivate {
					if _, hasSecurity := operation["security"]; !hasSecurity {
						operation["security"] = []fiber.Map{{"bearerAuth": []string{}}}
					}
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
		{"name": "Duty Teacher (Guru Piket)", "description": "Operasional harian guru piket: guru tidak hadir, izin gerbang siswa, dan buku tamu/kejadian"},
		{"name": "Homeroom", "description": "Daftar siswa dan validasi izin rombel Wali Kelas"},
		{"name": "Student", "description": "Overview dan e-Rapor pribadi siswa"},
		{"name": "Parent", "description": "Profil anak tertaut dan pengajuan izin online orang tua"},
		{"name": "Reports", "description": "Laporan presensi bulanan/semester dan laporan nilai ujian (JSON/CSV)"},
		{"name": "Moodle Bridge", "description": "Proxy kursus, tugas, dan nilai Moodle (Redis stale-while-revalidate)"},
		{"name": "Public", "description": "Portal publik CMS, verifikasi QR surat, dan pengaduan publik"},
		{"name": "CMS / Humas", "description": "Pengelolaan artikel, banner, pengumuman, alumni, dan moderasi feedback"},
		{"name": "Administration (TU)", "description": "Data induk SIS, GTK, E-Persuratan, serta bulk import/export CSV"},
		{"name": "Finance (Bendahara)", "description": "RKAS, Buku Kas Umum (BKU), pengajuan/pencairan dana, dan laporan keuangan"},
		{"name": "Facilities (Sarpras)", "description": "Inventaris aset, tiket kerusakan, booking ruang, dan log lab"},
		{"name": "Library & Lab", "description": "Katalog buku, sirkulasi peminjaman, dan bulk import/export CSV"},
		{"name": "Files (Local Storage)", "description": "Upload dan streaming dokumen privat lokal (localfs, magic-byte sniff)"},
		{"name": "Notifications", "description": "Pusat notifikasi in-app milik pengguna aktif"},
		{"name": "Worker & Monitor", "description": "Live traffic monitor Moodle, burst scan presensi, dan manajemen DLQ"},
	}

	return c.JSON(spec)
}

func refSchema(name string) fiber.Map {
	return fiber.Map{"$ref": "#/components/schemas/" + name}
}

func arrayRefSchema(name string) fiber.Map {
	return fiber.Map{
		"type":  "array",
		"items": refSchema(name),
	}
}

// envelopeSchema membungkus schema data sesuai SuccessEnvelope (dan opsional OffsetMeta) dari pkg/response.
func envelopeSchema(dataSchema fiber.Map, withPagination bool) fiber.Map {
	props := fiber.Map{
		"success": fiber.Map{"type": "boolean", "example": true},
		"data":    dataSchema,
	}
	required := []string{"success", "data"}
	if withPagination {
		props["meta"] = refSchema("PaginationMeta")
		required = append(required, "meta")
	}
	return fiber.Map{
		"type":       "object",
		"properties": props,
		"required":   required,
	}
}

func jsonBody(schema fiber.Map) fiber.Map {
	return fiber.Map{
		"required": true,
		"content": fiber.Map{
			"application/json": fiber.Map{
				"schema": schema,
			},
		},
	}
}

func queryParam(name, typ, desc string, required bool) fiber.Map {
	return fiber.Map{
		"name":        name,
		"in":          "query",
		"required":    required,
		"description": desc,
		"schema":      fiber.Map{"type": typ},
	}
}

func paginationParams() []fiber.Map {
	return []fiber.Map{
		queryParam("page", "integer", "Nomor halaman (mulai dari 1)", false),
		queryParam("limit", "integer", "Jumlah item per halaman", false),
	}
}

func okResp(desc string, schema fiber.Map) fiber.Map {
	resp := fiber.Map{"description": desc}
	if schema != nil {
		resp["content"] = fiber.Map{
			"application/json": fiber.Map{
				"schema": schema,
			},
		}
	}
	return resp
}

// csvOrJsonResp mendokumentasikan respons 200 yang mendukung application/json dan export text/csv.
func csvOrJsonResp(desc string, jsonSchema fiber.Map) fiber.Map {
	return fiber.Map{
		"description": desc,
		"content": fiber.Map{
			"application/json": fiber.Map{"schema": jsonSchema},
			"text/csv":         fiber.Map{"schema": fiber.Map{"type": "string", "format": "binary"}},
		},
	}
}

// moodleCacheEnvelope mendokumentasikan respons { success, data, meta: { cache } } dari /api/v1/moodle-bridge/*.
func moodleCacheEnvelope() fiber.Map {
	return fiber.Map{
		"type":     "object",
		"required": []string{"success", "data", "meta"},
		"properties": fiber.Map{
			"success": fiber.Map{"type": "boolean", "example": true},
			"data":    fiber.Map{"type": "object", "additionalProperties": true},
			"meta": fiber.Map{
				"type":     "object",
				"required": []string{"cache"},
				"properties": fiber.Map{
					"cache": fiber.Map{"type": "string", "enum": []string{"hit", "stale", "miss"}},
				},
			},
		},
	}
}

// errResp membentuk respons error sesuai ErrorEnvelope dari pkg/response.
func errResp(desc string) fiber.Map {
	return fiber.Map{
		"description": desc,
		"content": fiber.Map{
			"application/json": fiber.Map{
				"schema": refSchema("ApiError"),
			},
		},
	}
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
	case strings.HasPrefix(path, "/api/v1/duty-teacher"):
		return "Duty Teacher (Guru Piket)"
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
	case strings.HasPrefix(path, "/api/v1/finance"):
		return "Finance (Bendahara)"
	case strings.HasPrefix(path, "/api/v1/administration/"):
		return "Administration (TU)"
	case strings.HasPrefix(path, "/api/v1/master/"):
		return "Master Data (Lookup)"
	case strings.HasPrefix(path, "/api/v1/facilities/"):
		return "Facilities (Sarpras)"
	case strings.HasPrefix(path, "/api/v1/library/"):
		return "Library & Lab"
	case strings.HasPrefix(path, "/api/v1/files/"):
		return "Files (Local Storage)"
	case strings.HasPrefix(path, "/api/v1/notifications"):
		return "Notifications"
	default:
		return "System"
	}
}
