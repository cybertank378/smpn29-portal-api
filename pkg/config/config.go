package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAppEnv             = "development"
	defaultAppPort            = "8080"
	defaultReadTimeout        = 15 * time.Second
	defaultWriteTimeout       = 30 * time.Second
	defaultIdleTimeout        = 60 * time.Second
	defaultShutdownTimeout    = 10 * time.Second
	defaultDBConnectTimeout   = 5 * time.Second
	defaultDBMaxConns         = int32(25)
	defaultDBMinConns         = int32(2)
	defaultDBMaxConnLifetime  = 30 * time.Minute
	defaultDBMaxConnIdleTime  = 5 * time.Minute
	defaultRedisConnectTimeout = 5 * time.Second
	defaultCookieDomain       = ".smpn29jkt.sch.id"
	defaultAllowedOrigins     = "https://www.smpn29jkt.sch.id,https://smpn29jkt.sch.id"
	defaultJWTExpiry          = 60 * time.Minute
	defaultR2Region           = "auto"
	defaultStorageDriver      = "local"
	defaultLocalStorageDir    = "/var/lib/smpn29/storage"
	defaultOIDCIssuerURL      = "https://sso.smpn29jkt.sch.id"
	defaultDashboardURL       = "https://www.smpn29jkt.sch.id/dashboard"
	defaultAuthServiceURL     = "http://auth-service:8080"
	defaultAcademicServiceURL = "http://academic-service:8080"
	defaultOpsServiceURL      = "http://ops-service:8080"
	defaultWorkerServiceURL   = "http://worker-service:8080"
)

// Config menyimpan seluruh konfigurasi aplikasi dari environment variable.
type Config struct {
	AppEnv          string
	AppPort         string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration

	DatabaseURL       string
	DBConnectTimeout  time.Duration
	DBMaxConns        int32
	DBMinConns        int32
	DBMaxConnLifetime time.Duration
	DBMaxConnIdleTime time.Duration

	RedisURL            string
	RedisConnectTimeout time.Duration

	OIDCIssuerURL        string
	OIDCClientID         string
	OIDCClientSecret     string
	OIDCRedirectURL      string
	FrontendDashboardURL string
	JWTSecret            string
	JWTExpiry            time.Duration

	CookieDomain   string
	CookieSecure   bool
	AllowedOrigins string

	MoodleAPIURL    string
	MoodleAPIToken  string
	MoodleSyncToken string

	StorageDriver     string
	LocalStorageDir   string
	R2Endpoint        string
	R2AccessKeyID     string
	R2SecretAccessKey string
	R2Bucket          string
	R2Region          string
	R2PublicURL       string

	MoodleUpstreamLogPath string
	MoodleWorkerMap       string

	NotifyWebhookURL string
	NotifyAPIKey     string

	AuthServiceURL     string
	AcademicServiceURL string
	OpsServiceURL      string
	WorkerServiceURL   string
}

// Load membaca environment variable dan memvalidasi nilai numerik serta boolean.
func Load() (Config, error) {
	readTimeout, err := getDurationSeconds("APP_READ_TIMEOUT_SECONDS", defaultReadTimeout)
	if err != nil {
		return Config{}, err
	}

	writeTimeout, err := getDurationSeconds("APP_WRITE_TIMEOUT_SECONDS", defaultWriteTimeout)
	if err != nil {
		return Config{}, err
	}

	idleTimeout, err := getDurationSeconds("APP_IDLE_TIMEOUT_SECONDS", defaultIdleTimeout)
	if err != nil {
		return Config{}, err
	}

	shutdownTimeout, err := getDurationSeconds("APP_SHUTDOWN_TIMEOUT_SECONDS", defaultShutdownTimeout)
	if err != nil {
		return Config{}, err
	}

	dbConnectTimeout, err := getDurationSeconds("DB_CONNECT_TIMEOUT_SECONDS", defaultDBConnectTimeout)
	if err != nil {
		return Config{}, err
	}

	dbMaxConns, err := getInt32("DB_MAX_CONNS", defaultDBMaxConns)
	if err != nil {
		return Config{}, err
	}

	dbMinConns, err := getInt32("DB_MIN_CONNS", defaultDBMinConns)
	if err != nil {
		return Config{}, err
	}

	if dbMinConns > dbMaxConns {
		return Config{}, fmt.Errorf("konfigurasi DB_MIN_CONNS (%d) tidak boleh lebih besar dari DB_MAX_CONNS (%d)", dbMinConns, dbMaxConns)
	}

	dbMaxConnLifetime, err := getDurationMinutes("DB_MAX_CONN_LIFETIME_MINUTES", defaultDBMaxConnLifetime)
	if err != nil {
		return Config{}, err
	}

	dbMaxConnIdleTime, err := getDurationMinutes("DB_MAX_CONN_IDLE_TIME_MINUTES", defaultDBMaxConnIdleTime)
	if err != nil {
		return Config{}, err
	}

	redisConnectTimeout, err := getDurationSeconds("REDIS_CONNECT_TIMEOUT_SECONDS", defaultRedisConnectTimeout)
	if err != nil {
		return Config{}, err
	}

	jwtExpiry, err := getDurationMinutes("JWT_EXPIRY_MINUTES", defaultJWTExpiry)
	if err != nil {
		return Config{}, err
	}

	cookieSecure, err := getBool("COOKIE_SECURE", true)
	if err != nil {
		return Config{}, err
	}

	appPort := getString("APP_PORT", defaultAppPort)
	portNum, err := strconv.Atoi(appPort)
	if err != nil || portNum < 1 || portNum > 65535 {
		return Config{}, fmt.Errorf("konfigurasi APP_PORT tidak valid: %q", appPort)
	}

	cfg := Config{
		AppEnv:          getString("APP_ENV", defaultAppEnv),
		AppPort:         appPort,
		ReadTimeout:     readTimeout,
		WriteTimeout:    writeTimeout,
		IdleTimeout:     idleTimeout,
		ShutdownTimeout: shutdownTimeout,

		DatabaseURL:       strings.TrimSpace(os.Getenv("DATABASE_URL")),
		DBConnectTimeout:  dbConnectTimeout,
		DBMaxConns:        dbMaxConns,
		DBMinConns:        dbMinConns,
		DBMaxConnLifetime: dbMaxConnLifetime,
		DBMaxConnIdleTime: dbMaxConnIdleTime,

		RedisURL:            strings.TrimSpace(os.Getenv("REDIS_URL")),
		RedisConnectTimeout: redisConnectTimeout,

		OIDCIssuerURL:        getString("OIDC_ISSUER_URL", defaultOIDCIssuerURL),
		OIDCClientID:         strings.TrimSpace(os.Getenv("OIDC_CLIENT_ID")),
		OIDCClientSecret:     strings.TrimSpace(os.Getenv("OIDC_CLIENT_SECRET")),
		OIDCRedirectURL:      strings.TrimSpace(os.Getenv("OIDC_REDIRECT_URL")),
		FrontendDashboardURL: getString("FRONTEND_DASHBOARD_URL", defaultDashboardURL),
		JWTSecret:            strings.TrimSpace(os.Getenv("JWT_SECRET")),
		JWTExpiry:            jwtExpiry,

		CookieDomain:   getString("COOKIE_DOMAIN", defaultCookieDomain),
		CookieSecure:   cookieSecure,
		AllowedOrigins: getString("ALLOWED_ORIGINS", defaultAllowedOrigins),

		MoodleAPIURL:    strings.TrimSpace(os.Getenv("MOODLE_API_URL")),
		MoodleAPIToken:  strings.TrimSpace(os.Getenv("MOODLE_API_TOKEN")),
		MoodleSyncToken: strings.TrimSpace(os.Getenv("MOODLE_SYNC_TOKEN")),

		StorageDriver:     strings.ToLower(getString("STORAGE_DRIVER", defaultStorageDriver)),
		LocalStorageDir:   getString("LOCAL_STORAGE_DIR", defaultLocalStorageDir),
		R2Endpoint:        strings.TrimSpace(os.Getenv("R2_ENDPOINT")),
		R2AccessKeyID:     strings.TrimSpace(os.Getenv("R2_ACCESS_KEY_ID")),
		R2SecretAccessKey: strings.TrimSpace(os.Getenv("R2_SECRET_ACCESS_KEY")),
		R2Bucket:          strings.TrimSpace(os.Getenv("R2_BUCKET")),
		R2Region:          getString("R2_REGION", defaultR2Region),
		R2PublicURL:       strings.TrimSpace(os.Getenv("R2_PUBLIC_URL")),

		MoodleUpstreamLogPath: strings.TrimSpace(os.Getenv("MOODLE_UPSTREAM_LOG_PATH")),
		MoodleWorkerMap:       strings.TrimSpace(os.Getenv("MOODLE_WORKER_MAP")),

		NotifyWebhookURL: strings.TrimSpace(os.Getenv("NOTIFY_WEBHOOK_URL")),
		NotifyAPIKey:     strings.TrimSpace(os.Getenv("NOTIFY_API_KEY")),

		AuthServiceURL:     strings.TrimRight(getString("AUTH_SERVICE_URL", defaultAuthServiceURL), "/"),
		AcademicServiceURL: strings.TrimRight(getString("ACADEMIC_SERVICE_URL", defaultAcademicServiceURL), "/"),
		OpsServiceURL:      strings.TrimRight(getString("OPS_SERVICE_URL", defaultOpsServiceURL), "/"),
		WorkerServiceURL:   strings.TrimRight(getString("WORKER_SERVICE_URL", defaultWorkerServiceURL), "/"),
	}

	if cfg.StorageDriver != "local" && cfg.StorageDriver != "r2" && cfg.StorageDriver != "hybrid" {
		return Config{}, fmt.Errorf("konfigurasi STORAGE_DRIVER tidak valid: %q (gunakan 'hybrid', 'local', atau 'r2')", cfg.StorageDriver)
	}

	if cfg.AppEnv == "production" && len(cfg.JWTSecret) < 32 {
		return Config{}, fmt.Errorf("konfigurasi JWT_SECRET wajib minimal 32 karakter pada mode production")
	}

	return cfg, nil
}

// AllowedOriginsList mengembalikan daftar origin CORS yang sudah dibersihkan.
func (c Config) AllowedOriginsList() []string {
	parts := strings.Split(c.AllowedOrigins, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return origins
}

func getString(key, fallback string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	return val
}

func getInt32(key string, fallback int32) (int32, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	val, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || val <= 0 {
		return 0, fmt.Errorf("konfigurasi %s harus berupa bilangan bulat positif, diterima: %q", key, raw)
	}
	return int32(val), nil
}

func getBool(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	val, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("konfigurasi %s harus berupa boolean, diterima: %q", key, raw)
	}
	return val, nil
}

func getDurationSeconds(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	sec, err := strconv.Atoi(raw)
	if err != nil || sec <= 0 {
		return 0, fmt.Errorf("konfigurasi %s harus berupa detik positif, diterima: %q", key, raw)
	}
	return time.Duration(sec) * time.Second, nil
}

func getDurationMinutes(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	min, err := strconv.Atoi(raw)
	if err != nil || min <= 0 {
		return 0, fmt.Errorf("konfigurasi %s harus berupa menit positif, diterima: %q", key, raw)
	}
	return time.Duration(min) * time.Minute, nil
}
