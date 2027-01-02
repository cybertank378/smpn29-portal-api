package academic

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	sharedmw "github.com/smpn29jkt/smpn29-portal-api/pkg/middleware"
	"github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/moodle"
	acadpg "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/adapter/postgres"
	acadhttp "github.com/smpn29jkt/smpn29-portal-api/services/academic/internal/delivery/http"
)

type redisJobQueueAdapter struct {
	rdb *goredis.Client
}

func (q redisJobQueueAdapter) Push(ctx context.Context, queue string, raw []byte) error {
	return q.rdb.RPush(ctx, queue, raw).Err()
}

// Config menyimpan parameter inisialisasi microservice academic-service.
type Config struct {
	JWTSecret      string
	MoodleAPIURL   string
	MoodleAPIToken string
}

// Register memasang seluruh route academic-service ke aplikasi Fiber.
func Register(
	app *fiber.App,
	cfg Config,
	pgPool *pgxpool.Pool,
	cache moodle.CacheStore,
	revoker sharedmw.SessionRevoker,
	log *slog.Logger,
	pingFn func(ctx context.Context) (pgUp bool, redisUp bool),
) {
	repo := acadpg.NewRepository(pgPool)
	moodleClient := moodle.New(moodle.Config{
		APIURL:   cfg.MoodleAPIURL,
		APIToken: cfg.MoodleAPIToken,
		Timeout:  5 * time.Second,
		FreshTTL: 5 * time.Minute,
		StaleTTL: 15 * time.Minute,
	}, cache, log)

	handler := acadhttp.NewHandler(repo, moodleClient)
	requireAuth := sharedmw.RequireAuth(cfg.JWTSecret, revoker, nil)

	healthFn := func(c *fiber.Ctx) error {
		checkCtx, cancel := context.WithTimeout(c.UserContext(), 3*time.Second)
		defer cancel()

		pgUp, redisUp := pingFn(checkCtx)
		pgStatus := "down"
		if pgUp {
			pgStatus = "up"
		}
		redisStatus := "down"
		if redisUp {
			redisStatus = "up"
		}
		if !pgUp || !redisUp {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"success": false,
				"error": fiber.Map{
					"code":    "DEPENDENCY_UNAVAILABLE",
					"message": "Sebagian layanan pendukung academic-service tidak tersedia.",
				},
			})
		}
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"success": true,
			"data": fiber.Map{
				"status":  "ok",
				"service": "smpn29-academic-service",
				"dependencies": fiber.Map{
					"postgres": pgStatus,
					"redis":    redisStatus,
				},
			},
		})
	}

	handler.RegisterRoutes(app, requireAuth, healthFn)
	acadhttp.RegisterMasterDataRoutes(app, requireAuth, repo)
	acadhttp.RegisterMasterLookupRoutes(app, requireAuth, repo, cache)
	acadhttp.RegisterCalendarRoutes(app, requireAuth, repo)
	acadhttp.RegisterPortalExtendedRoutes(app, requireAuth, repo)
	acadhttp.RegisterStudentSelfRoutes(app, requireAuth, repo)
	acadhttp.RegisterParentCharacterRoutes(app, requireAuth, repo)
	acadhttp.RegisterTeacherSelfRoutes(app, requireAuth, repo)
	acadhttp.RegisterTeacherCharacterRoutes(app, requireAuth, repo)
	acadhttp.RegisterTeacherDocsAttendanceRoutes(app, requireAuth, repo)
	acadhttp.RegisterTeacherGradesRoutes(app, requireAuth, repo)
	acadhttp.RegisterDutyTeacherRoutes(app, requireAuth, repo)
	acadhttp.RegisterTeachingAssignmentsRoutes(app, requireAuth, repo)
	acadhttp.RegisterExamSchedulesRoutes(app, requireAuth, repo)
	var jobQueue acadhttp.AsyncJobQueue
	if rawProvider, ok := cache.(interface{ Raw() *goredis.Client }); ok && rawProvider.Raw() != nil {
		jobQueue = redisJobQueueAdapter{rdb: rawProvider.Raw()}
	}
	acadhttp.RegisterCurriculumControlRoutes(app, requireAuth, repo, jobQueue)
	acadhttp.RegisterReportsRoutes(app, requireAuth, repo)
	acadhttp.RegisterStudentAffairsCompleteRoutes(app, requireAuth, repo)
	acadhttp.RegisterDisciplineActionsRoutes(app, requireAuth, repo)
	acadhttp.RegisterExtracurricularRecordsRoutes(app, requireAuth, repo)
	acadhttp.RegisterStudentEventsRoutes(app, requireAuth, repo)
	acadhttp.RegisterRolesCompleteRoutes(app, requireAuth, repo)
	acadhttp.RegisterMoodleGradeSyncRoute(app, requireAuth, repo, moodleClient)
}
