package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"
)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	// SC_URL: Base URL for inter-service calls (events endpoint)
	SCURL string

	// DS_URL: PostgreSQL DSN
	DSURL string

	// DS_USERNAME / DS_PASSWORD: optional separate DB credentials
	DSUsername string
	DSPassword string

	// CRYPTO_PASSWD: password for AES-256-GCM encryption of credentials/parameters
	CryptoPasswd string

	// SENIOR_API_KEY: injected as senior-api-key header on outbound inter-service calls
	SeniorAPIKey string

	// PLATFORM_API_KEY: static API key for management API auth (empty = disabled)
	PlatformAPIKey string

	// DEFAULT_SCHEMA: override schema derivation (empty = derive from clientPrefix)
	DefaultSchema string

	// SCHEDULE_APPLY_NOW: if true, every save immediately promotes to main and upserts the schedule
	ScheduleApplyNow bool

	// QUEUE_POLL_INTERVAL: dispatcher poll interval for execution_queue
	QueuePollInterval time.Duration

	// PORT: HTTP listen port (default 8080)
	Port int

	// GRPC_PORT: gRPC listen port for executor metrics streaming (default 9090)
	GRPCPort int

	// LOG_LEVEL: logging verbosity (debug/info/warn/error)
	LogLevel slog.Level

	// METRICS_ENABLED: opt-in flag for Prometheus metrics and OTEL tracing (default false)
	MetricsEnabled bool

	// OTEL_EXPORTER_ENDPOINT: OTLP HTTP exporter endpoint (e.g. "http://localhost:4318")
	// Empty means tracing is disabled even if METRICS_ENABLED=true.
	OTELExporterEndpoint string

	// OTEL_SERVICE_NAME: service name reported in traces (default "gohnnect")
	OTELServiceName string
}

// Load reads all configuration from environment variables and returns a Config.
// Fatal misconfiguration (e.g. missing required values) panics — this is intentional
// per DEVELOPMENT.md: panic is allowed only in main() init for fatal misconfiguration.
func Load() *Config {
	cfg := &Config{
		SCURL:                envOrDefault("SC_URL", "http://localhost:9000"),
		DSURL:                os.Getenv("DS_URL"),
		DSUsername:           os.Getenv("DS_USERNAME"),
		DSPassword:           os.Getenv("DS_PASSWORD"),
		CryptoPasswd:         os.Getenv("CRYPTO_PASSWD"),
		SeniorAPIKey:         os.Getenv("SENIOR_API_KEY"),
		PlatformAPIKey:       os.Getenv("PLATFORM_API_KEY"),
		DefaultSchema:        os.Getenv("DEFAULT_SCHEMA"),
		ScheduleApplyNow:     envBool("SCHEDULE_APPLY_NOW", false),
		QueuePollInterval:    envDuration("QUEUE_POLL_INTERVAL", time.Second),
		Port:                 envInt("PORT", 8080),
		GRPCPort:             envInt("GRPC_PORT", 9090),
		LogLevel:             envLogLevel("LOG_LEVEL", slog.LevelInfo),
		MetricsEnabled:       envBool("METRICS_ENABLED", false),
		OTELExporterEndpoint: os.Getenv("OTEL_EXPORTER_ENDPOINT"),
		OTELServiceName:      envOrDefault("OTEL_SERVICE_NAME", "gohnnect"),
	}

	if cfg.DSURL == "" {
		panic("DS_URL environment variable is required")
	}

	if cfg.PlatformAPIKey == "" {
		// Dev/test mode: auth disabled. Log a startup warning — will be printed by caller.
		_ = fmt.Sprintf("WARNING: PLATFORM_API_KEY is not set — management API authentication is DISABLED (dev/test mode only)")
	}

	return cfg
}

// PlatformAPIKeyDisabled returns true if management API auth is disabled (empty key).
func (c *Config) PlatformAPIKeyDisabled() bool {
	return c.PlatformAPIKey == ""
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func envDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

func envLogLevel(key string, def slog.Level) slog.Level {
	v := os.Getenv(key)
	switch v {
	case "debug", "DEBUG":
		return slog.LevelDebug
	case "warn", "WARN":
		return slog.LevelWarn
	case "error", "ERROR":
		return slog.LevelError
	default:
		return def
	}
}
