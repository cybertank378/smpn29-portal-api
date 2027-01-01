package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	authhttp "github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/delivery/http"
	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

type stubMoodleSyncRepo struct{}

func (stubMoodleSyncRepo) GetMoodleUserByIdentifier(_ context.Context, identifier string) (domain.MoodleUserProfile, error) {
	if identifier == "budi.7a" {
		return domain.MoodleUserProfile{
			ID:             "u-1",
			Username:       "budi.7a",
			Email:          "budi@smpn29jkt.sch.id",
			FullName:       "Budi Santoso",
			IDNumber:       "0012345678",
			Roles:          []string{"STUDENT"},
			MoodleRole:     domain.MapPortalRoleToMoodle([]string{"STUDENT"}),
			IsActive:       true,
			Class:          &domain.MoodleClassInfo{ID: "c-7a", Name: "7A", GradeLevel: 7, AcademicYear: "2026/2027"},
			CohortIDNumber: domain.FormatCohortIDNumber("2026/2027", "7A"),
		}, nil
	}
	return domain.MoodleUserProfile{}, errors.New("not found")
}

func (stubMoodleSyncRepo) ListMoodleUsers(_ context.Context, _, _ string, _ domain.Pagination) ([]domain.MoodleUserProfile, int, error) {
	return []domain.MoodleUserProfile{
		{ID: "u-1", Username: "budi.7a", MoodleRole: "student", CohortIDNumber: "2026-2027-7A"},
	}, 1, nil
}

// TestMoodleSyncHandler_Blackbox menguji endpoint akses data user & kelas untuk Moodle (AAA, positive & negative).
func TestMoodleSyncHandler_Blackbox(t *testing.T) {
	const syncToken = "moodle-service-token-min-32-chars!"
	app := fiber.New()
	authhttp.NewMoodleSyncHandler(stubMoodleSyncRepo{}, syncToken).RegisterRoutes(app)

	t.Run("Positive_ReturnsUserAndClassWithValidBearer", func(t *testing.T) {
		// Arrange
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/moodle/users/budi.7a", nil)
		req.Header.Set("Authorization", "Bearer "+syncToken)

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("diharapkan 200, dapat err=%v status=%d", err, resp.StatusCode)
		}
		var body struct {
			Success bool                     `json:"success"`
			Data    domain.MoodleUserProfile `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("gagal decode JSON: %v", err)
		}
		if body.Data.MoodleRole != "student" || body.Data.CohortIDNumber != "2026-2027-7A" || body.Data.Class == nil {
			t.Fatalf("payload Moodle tidak sesuai: %+v", body.Data)
		}
	})

	t.Run("Negative_MissingBearerReturns401", func(t *testing.T) {
		// Arrange
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/moodle/users/budi.7a", nil)

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("diharapkan 401 tanpa Bearer token, dapat err=%v status=%d", err, resp.StatusCode)
		}
	})

	t.Run("Negative_InvalidBearerReturns401", func(t *testing.T) {
		// Arrange
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/moodle/users", nil)
		req.Header.Set("Authorization", "Bearer wrong-token")

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("diharapkan 401 untuk token salah, dapat err=%v status=%d", err, resp.StatusCode)
		}
	})

	t.Run("Negative_UserNotFoundReturns404", func(t *testing.T) {
		// Arrange
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/moodle/users/tidak-ada", nil)
		req.Header.Set("Authorization", "Bearer "+syncToken)

		// Act
		resp, err := app.Test(req)

		// Assert
		if err != nil || resp.StatusCode != http.StatusNotFound {
			t.Fatalf("diharapkan 404 untuk user tidak ada, dapat err=%v status=%d", err, resp.StatusCode)
		}
	})
}
