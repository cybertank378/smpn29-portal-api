package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fetchOpenAPISpec(t *testing.T) map[string]any {
	t.Helper()
	app := NewApp(Config{}, nil)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if err != nil {
		t.Fatalf("GET /openapi.json gagal: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("diharapkan HTTP 200 dari /openapi.json, dapat %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("gagal membaca body /openapi.json: %v", err)
	}
	var spec map[string]any
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("output /openapi.json bukan JSON valid: %v", err)
	}
	return spec
}

func collectRefs(node any, out map[string]bool) {
	switch v := node.(type) {
	case map[string]any:
		if ref, ok := v["$ref"].(string); ok {
			if name, trimmed := strings.CutPrefix(ref, "#/components/schemas/"); trimmed {
				out[name] = true
			}
		}
		for _, child := range v {
			collectRefs(child, out)
		}
	case []any:
		for _, item := range v {
			collectRefs(item, out)
		}
	}
}

func TestOpenAPISpec_Integrity(t *testing.T) {
	spec := fetchOpenAPISpec(t)

	paths, ok := spec["paths"].(map[string]any)
	if !ok || len(paths) == 0 {
		t.Fatal("paths pada /openapi.json kosong atau tidak valid")
	}
	components, ok := spec["components"].(map[string]any)
	if !ok {
		t.Fatal("components pada /openapi.json tidak ditemukan")
	}
	schemas, ok := components["schemas"].(map[string]any)
	if !ok || len(schemas) == 0 {
		t.Fatal("components.schemas kosong atau tidak valid")
	}

	// 1. Semua $ref yang dipakai di paths & schemas harus ada di components.schemas
	usedRefs := make(map[string]bool)
	collectRefs(paths, usedRefs)
	// Telusuri transitive refs antar schema (mis. AuthCallbackData -> AuthUser)
	for {
		before := len(usedRefs)
		for name := range usedRefs {
			if schemaDef, exists := schemas[name]; exists {
				collectRefs(schemaDef, usedRefs)
			}
		}
		if len(usedRefs) == before {
			break
		}
	}
	for ref := range usedRefs {
		if _, exists := schemas[ref]; !exists {
			t.Errorf("$ref '#/components/schemas/%s' tidak ditemukan di components.schemas", ref)
		}
	}

	// 2. Setiap POST dan PATCH (kecuali endpoint aksi tanpa body) wajib memiliki requestBody
	exemptNoBody := map[string]bool{
		"POST /api/v1/auth/logout":                    true,
		"PATCH /api/v1/library/loans/{id}/return":     true,
		"PATCH /api/v1/notifications/read-all":        true,
		"PATCH /api/v1/notifications/{id}/read":            true,
		"PATCH /api/v1/finance/disbursements/{id}/disburse":   true,
		"PATCH /api/v1/finance/disbursements/{id}/verify-spj": true,
	}

	// Pastikan seluruh route fitur baru tercatat di /openapi.json
	requiredNewPaths := []string{
		"/api/v1/finance/overview",
		"/api/v1/finance/budgets",
		"/api/v1/finance/budgets/import",
		"/api/v1/finance/budgets/{id}",
		"/api/v1/finance/transactions",
		"/api/v1/finance/transactions/{id}",
		"/api/v1/finance/disbursements",
		"/api/v1/finance/disbursements/{id}/approve",
		"/api/v1/finance/disbursements/{id}/disburse",
		"/api/v1/finance/disbursements/{id}/spj",
		"/api/v1/finance/spj/{docId}",
		"/api/v1/finance/disbursements/{id}/verify-spj",
		"/api/v1/finance/reports/realization",
		"/api/v1/finance/reports/bku",
		"/api/v1/facilities/rooms",
		"/api/v1/facilities/rooms/{id}",
		"/api/v1/master/academic-years/active",
		"/api/v1/master/classes",
		"/api/v1/master/subjects",
		"/api/v1/master/rooms",
		"/api/v1/master/teachers",
		"/api/v1/master/students",
		"/api/v1/admin/permissions",
		"/api/v1/admin/roles",
		"/api/v1/admin/roles/{id}",
		"/api/v1/admin/roles/{id}/permissions",
		"/api/v1/notifications",
		"/api/v1/notifications/read-all",
		"/api/v1/notifications/{id}/read",
		"/api/v1/public/calendar",
		"/api/v1/curriculum/academic-years",
		"/api/v1/curriculum/academic-years/{id}/activate",
		"/api/v1/curriculum/classes",
		"/api/v1/curriculum/classes/{id}",
		"/api/v1/curriculum/classes/promote",
		"/api/v1/curriculum/subjects",
		"/api/v1/curriculum/subjects/{id}",
		"/api/v1/administration/mutations",
		"/api/v1/administration/incoming-letters",
		"/api/v1/administration/incoming-letters/{id}",
		"/api/v1/administration/incoming-letters/{id}/dispositions",
		"/api/v1/administration/dispositions/{id}/status",
		"/api/v1/student-affairs/overview",
		"/api/v1/student-affairs/discipline-points/watchlist",
		"/api/v1/student-affairs/discipline-actions",
		"/api/v1/student-affairs/discipline-actions/{id}",
		"/api/v1/student-affairs/extracurriculars/{id}/attendances",
		"/api/v1/student-affairs/extracurriculars/{id}/attendances/batch",
		"/api/v1/student-affairs/extracurriculars/{id}/grades",
		"/api/v1/student-affairs/extracurriculars/{id}/grades/batch",
		"/api/v1/student-affairs/events",
		"/api/v1/student-affairs/events/{id}",
		"/api/v1/curriculum/overview",
		"/api/v1/curriculum/teaching-assignments",
		"/api/v1/curriculum/teaching-assignments/{id}",
		"/api/v1/curriculum/teacher-workloads",
		"/api/v1/curriculum/exam-schedules",
		"/api/v1/curriculum/exam-schedules/{id}",
		"/api/v1/curriculum/report-cards/publish",
		"/api/v1/curriculum/report-cards/generate-pdf",
		"/api/v1/curriculum/journals/compliance",
		"/api/v1/curriculum/duty-schedules",
		"/api/v1/curriculum/duty-schedules/{id}",
		"/api/v1/duty-teacher/today",
		"/api/v1/duty-teacher/teacher-absences",
		"/api/v1/duty-teacher/teacher-absences/{id}",
		"/api/v1/duty-teacher/gate-passes",
		"/api/v1/duty-teacher/logs",
		"/api/v1/duty-teacher/logs/{id}",
		"/api/v1/curriculum/calendar",
		"/api/v1/curriculum/calendar/{id}",
		"/api/v1/teacher/profile",
		"/api/v1/teacher/schedules",
		"/api/v1/teacher/classes",
		"/api/v1/teacher/classes/{classId}/students",
		"/api/v1/teacher/teaching-documents",
		"/api/v1/teacher/teaching-documents/{id}",
		"/api/v1/teacher/attendances",
		"/api/v1/teacher/attendances/batch",
		"/api/v1/teacher/exam-grades",
		"/api/v1/teacher/exam-grades/{id}",
		"/api/v1/teacher/discipline-points",
		"/api/v1/teacher/counseling-referrals",
		"/api/v1/parent/leave-requests",
		"/api/v1/parent/children/{studentId}/profile",
		"/api/v1/parent/children/{studentId}/report-cards",
		"/api/v1/parent/children/{studentId}/attendances",
		"/api/v1/parent/children/{studentId}/grades",
		"/api/v1/parent/children/{studentId}/discipline-points",
		"/api/v1/parent/children/{studentId}/achievements",
		"/api/v1/parent/children/{studentId}/extracurriculars",
		"/api/v1/parent/children/{studentId}/ews",
		"/api/v1/parent/children/{studentId}/library-loans",
		"/api/v1/student/profile",
		"/api/v1/student/schedules",
		"/api/v1/student/attendances",
		"/api/v1/student/grades",
		"/api/v1/student/discipline-points",
		"/api/v1/student/achievements",
		"/api/v1/student/extracurriculars",
		"/api/v1/student/extracurriculars/available",
		"/api/v1/student/extracurriculars/register",
		"/api/v1/student/extracurriculars/{id}/unregister",
		"/api/v1/student/leave-requests",
		"/api/v1/student/library-loans",
		"/api/v1/homeroom/attendances/summary",
		"/api/v1/homeroom/discipline-points",
		"/api/v1/homeroom/report-cards/{id}/notes",
	}
	for _, p := range requiredNewPaths {
		if _, exists := paths[p]; !exists {
			t.Errorf("route baru belum tercatat di /openapi.json: %s", p)
		}
	}
	for path, methodsRaw := range paths {
		methods, ok := methodsRaw.(map[string]any)
		if !ok {
			continue
		}
		for method, opRaw := range methods {
			m := strings.ToUpper(method)
			op, ok := opRaw.(map[string]any)
			if !ok {
				continue
			}
			if (m == "POST" || m == "PATCH") && !exemptNoBody[m+" "+path] {
				if _, hasBody := op["requestBody"]; !hasBody {
					t.Errorf("operasi %s %s belum memiliki requestBody", m, path)
				}
			}

			// 4. Endpoint /api/v1/auth/moodle/* wajib memakai moodleSyncAuth, bukan bearerAuth
			if strings.HasPrefix(path, "/api/v1/auth/moodle/") {
				secList, _ := op["security"].([]any)
				hasMoodle := false
				hasBearer := false
				for _, entry := range secList {
					if secMap, ok := entry.(map[string]any); ok {
						if _, ok := secMap["moodleSyncAuth"]; ok {
							hasMoodle = true
						}
						if _, ok := secMap["bearerAuth"]; ok {
							hasBearer = true
						}
					}
				}
				if !hasMoodle || hasBearer {
					t.Errorf("operasi %s %s harus memakai moodleSyncAuth dan bukan bearerAuth (moodle=%v bearer=%v)", m, path, hasMoodle, hasBearer)
				}
			}
		}
	}

	// 3. Tidak boleh ada schema yatim di components.schemas yang tidak terpakai
	for name := range schemas {
		if !usedRefs[name] {
			t.Errorf("schema yatim ditemukan di components.schemas: %s", name)
		}
	}
}
