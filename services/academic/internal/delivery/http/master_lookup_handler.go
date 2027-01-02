package http

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/smpn29jkt/smpn29-portal-api/pkg/response"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
)

const (
	masterLookupTTL             = 10 * time.Minute
	masterActiveYearCacheKey    = "master:academic-years:active"
	masterClassesCacheKeyPrefix = "master:classes:"
	masterSubjectsCacheKey      = "master:subjects:active"
)

// LookupCacheStore adalah subset minimal Redis cache untuk lookup master data.
type LookupCacheStore interface {
	GetBytes(ctx context.Context, key string) ([]byte, bool, error)
	SetBytes(ctx context.Context, key string, value []byte, ttl time.Duration) error
}

// AcademicLookupRepository mendefinisikan operasi lookup ringan lintas role di academic-service.
type AcademicLookupRepository interface {
	GetActiveAcademicYear(ctx context.Context) (acadpg.AcademicYearRecord, error)
	ListClassesLookup(ctx context.Context, academicYear string) ([]acadpg.LookupClass, error)
	ListSubjectsLookup(ctx context.Context) ([]acadpg.LookupSubject, error)
}

// RegisterMasterLookupRoutes mendaftarkan endpoint GET /api/v1/master/* milik academic-service dengan cache Redis.
func RegisterMasterLookupRoutes(app *fiber.App, requireAuth fiber.Handler, repo AcademicLookupRepository, cache LookupCacheStore) {
	master := app.Group("/api/v1/master", requireAuth)

	master.Get("/academic-years/active", func(c *fiber.Ctx) error {
		if cache != nil {
			if raw, hit, err := cache.GetBytes(c.UserContext(), masterActiveYearCacheKey); err == nil && hit {
				var cached acadpg.AcademicYearRecord
				if json.Unmarshal(raw, &cached) == nil {
					return response.Success(c, fiber.StatusOK, cached, fiber.Map{"cache": "hit"})
				}
			}
		}
		item, err := repo.GetActiveAcademicYear(c.UserContext())
		if err != nil {
			return response.Error(c, fiber.StatusNotFound, "ACTIVE_ACADEMIC_YEAR_NOT_FOUND", "Belum ada tahun ajaran aktif yang ditetapkan.")
		}
		if cache != nil {
			if b, err := json.Marshal(item); err == nil {
				_ = cache.SetBytes(c.UserContext(), masterActiveYearCacheKey, b, masterLookupTTL)
			}
		}
		return response.Success(c, fiber.StatusOK, item, fiber.Map{"cache": "miss"})
	})

	master.Get("/classes", func(c *fiber.Ctx) error {
		year := strings.TrimSpace(c.Query("academicYear"))
		cacheKey := masterClassesCacheKeyPrefix + year
		if year == "" {
			cacheKey = masterClassesCacheKeyPrefix + "all"
		}
		if cache != nil {
			if raw, hit, err := cache.GetBytes(c.UserContext(), cacheKey); err == nil && hit {
				var cached []acadpg.LookupClass
				if json.Unmarshal(raw, &cached) == nil {
					return response.Success(c, fiber.StatusOK, cached, fiber.Map{"cache": "hit"})
				}
			}
		}
		items, err := repo.ListClassesLookup(c.UserContext(), year)
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "CLASS_LOOKUP_ERROR", "Gagal memuat lookup kelas.")
		}
		if cache != nil {
			if b, err := json.Marshal(items); err == nil {
				_ = cache.SetBytes(c.UserContext(), cacheKey, b, masterLookupTTL)
			}
		}
		return response.Success(c, fiber.StatusOK, items, fiber.Map{"cache": "miss"})
	})

	master.Get("/subjects", func(c *fiber.Ctx) error {
		if cache != nil {
			if raw, hit, err := cache.GetBytes(c.UserContext(), masterSubjectsCacheKey); err == nil && hit {
				var cached []acadpg.LookupSubject
				if json.Unmarshal(raw, &cached) == nil {
					return response.Success(c, fiber.StatusOK, cached, fiber.Map{"cache": "hit"})
				}
			}
		}
		items, err := repo.ListSubjectsLookup(c.UserContext())
		if err != nil {
			return response.Error(c, fiber.StatusInternalServerError, "SUBJECT_LOOKUP_ERROR", "Gagal memuat lookup mata pelajaran.")
		}
		if cache != nil {
			if b, err := json.Marshal(items); err == nil {
				_ = cache.SetBytes(c.UserContext(), masterSubjectsCacheKey, b, masterLookupTTL)
			}
		}
		return response.Success(c, fiber.StatusOK, items, fiber.Map{"cache": "miss"})
	})
}
