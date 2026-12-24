package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

const protocolHTTPProtobuf = "http/protobuf"

type Config struct {
	HTTPAddr        string
	GRPCAddr        string
	LogLevel        slog.Level
	ShutdownTimeout time.Duration

	HTTPReadTimeout       time.Duration
	HTTPReadHeaderTimeout time.Duration
	HTTPWriteTimeout      time.Duration
	HTTPIdleTimeout       time.Duration

	DatabaseURL             string
	DatabaseMaxConns        int32
	DatabaseMinConns        int32
	DatabaseConnectTimeout  time.Duration
	DatabaseQueryTimeout    time.Duration
	DatabaseMaxConnLifetime time.Duration

	ServiceVersion string
	OTLPEndpoint   string
	OTLPProtocol   string

	PositionCheckInterval time.Duration
	PositionStaleAfter    time.Duration
	PositionWorkers       int
	PositionQueueSize     int
	PushGRPCAddr          string
	PushRequestTimeout    time.Duration

	BrokerBrokers        []string
	TripEventsTopic      string
	TripCommandsTopic    string
	TripCommandsDLQTopic string
	ConsumerGroup        string
	ConsumerLagInterval  time.Duration
	EventPublishTimeout  time.Duration
}

func Load() (*Config, error) {
	var errs []string

	cfg := &Config{
		HTTPAddr:       getEnvDefault("HTTP_ADDR", ":8080"),
		GRPCAddr:       getEnvDefault("GRPC_ADDR", ":9091"),
		ServiceVersion: getEnvDefault("SERVICE_VERSION", "dev"),
	}

	cfg.LogLevel = parseLogLevel(getEnvDefault("LOG_LEVEL", "info"), &errs)

	cfg.HTTPReadTimeout = getDurationDefault("HTTP_READ_TIMEOUT", 5*time.Second, &errs)
	cfg.HTTPReadHeaderTimeout = getDurationDefault("HTTP_READ_HEADER_TIMEOUT", 3*time.Second, &errs)
	cfg.HTTPWriteTimeout = getDurationDefault("HTTP_WRITE_TIMEOUT", 10*time.Second, &errs)
	cfg.HTTPIdleTimeout = getDurationDefault("HTTP_IDLE_TIMEOUT", 60*time.Second, &errs)

	cfg.ShutdownTimeout = mustDuration("SHUTDOWN_TIMEOUT", &errs)
	cfg.DatabaseURL = mustString("DATABASE_URL", &errs)
	cfg.DatabaseMaxConns = mustInt32("DATABASE_MAX_CONNS", &errs)
	cfg.DatabaseMinConns = mustInt32("DATABASE_MIN_CONNS", &errs)
	cfg.DatabaseConnectTimeout = mustDuration("DATABASE_CONNECT_TIMEOUT", &errs)
	cfg.DatabaseQueryTimeout = mustDuration("DATABASE_QUERY_TIMEOUT", &errs)
	cfg.DatabaseMaxConnLifetime = mustDuration("DATABASE_MAX_CONN_LIFETIME", &errs)

	cfg.OTLPEndpoint = mustString("OTEL_EXPORTER_OTLP_ENDPOINT", &errs)
	cfg.OTLPProtocol = getEnvDefault("OTEL_EXPORTER_OTLP_PROTOCOL", protocolHTTPProtobuf)
	if cfg.OTLPProtocol != protocolHTTPProtobuf {
		errs = append(errs, fmt.Sprintf("OTEL_EXPORTER_OTLP_PROTOCOL: unsupported %q, only %q", cfg.OTLPProtocol, protocolHTTPProtobuf))
	}

	cfg.PositionCheckInterval = getDurationDefault("POSITION_CHECK_INTERVAL", 30*time.Second, &errs)
	cfg.PositionStaleAfter = getDurationDefault("POSITION_STALE_AFTER", 60*time.Second, &errs)
	cfg.PositionWorkers = getIntDefault("POSITION_WORKERS", 4, &errs)
	cfg.PositionQueueSize = getIntDefault("POSITION_QUEUE_SIZE", 100, &errs)
	cfg.PushGRPCAddr = mustString("PUSH_GRPC_ADDR", &errs)
	cfg.PushRequestTimeout = getDurationDefault("PUSH_REQUEST_TIMEOUT", time.Second, &errs)

	cfg.BrokerBrokers = mustStringList("BROKER_BROKERS", &errs)
	cfg.TripEventsTopic = getEnvDefault("TRIP_EVENTS_TOPIC", "trip.events.v1")
	cfg.TripCommandsTopic = getEnvDefault("TRIP_COMMANDS_TOPIC", "trip.commands.v1")
	cfg.TripCommandsDLQTopic = getEnvDefault("TRIP_COMMANDS_DLQ_TOPIC", "trip.commands.v1.dlq")
	cfg.ConsumerGroup = getEnvDefault("CONSUMER_GROUP", "trip-service")
	cfg.ConsumerLagInterval = getDurationDefault("CONSUMER_LAG_INTERVAL", 15*time.Second, &errs)
	cfg.EventPublishTimeout = getDurationDefault("EVENT_PUBLISH_TIMEOUT", 2*time.Second, &errs)

	validateRanges(cfg, &errs)

	if len(errs) > 0 {
		return nil, fmt.Errorf("invalid config: %v", errs)
	}
	return cfg, nil
}

func validateRanges(cfg *Config, errs *[]string) {
	positiveDurations := []struct {
		name string
		v    time.Duration
	}{
		{"SHUTDOWN_TIMEOUT", cfg.ShutdownTimeout},
		{"HTTP_READ_TIMEOUT", cfg.HTTPReadTimeout},
		{"HTTP_READ_HEADER_TIMEOUT", cfg.HTTPReadHeaderTimeout},
		{"HTTP_WRITE_TIMEOUT", cfg.HTTPWriteTimeout},
		{"HTTP_IDLE_TIMEOUT", cfg.HTTPIdleTimeout},
		{"DATABASE_CONNECT_TIMEOUT", cfg.DatabaseConnectTimeout},
		{"DATABASE_QUERY_TIMEOUT", cfg.DatabaseQueryTimeout},
		{"DATABASE_MAX_CONN_LIFETIME", cfg.DatabaseMaxConnLifetime},
		{"POSITION_CHECK_INTERVAL", cfg.PositionCheckInterval},
		{"POSITION_STALE_AFTER", cfg.PositionStaleAfter},
		{"PUSH_REQUEST_TIMEOUT", cfg.PushRequestTimeout},
		{"CONSUMER_LAG_INTERVAL", cfg.ConsumerLagInterval},
		{"EVENT_PUBLISH_TIMEOUT", cfg.EventPublishTimeout},
	}
	for _, d := range positiveDurations {
		if d.v <= 0 {
			*errs = append(*errs, fmt.Sprintf("%s: must be > 0, got %s", d.name, d.v))
		}
	}

	if cfg.PositionWorkers <= 0 {
		*errs = append(*errs, fmt.Sprintf("POSITION_WORKERS: must be > 0, got %d", cfg.PositionWorkers))
	}
	if cfg.PositionQueueSize <= 0 {
		*errs = append(*errs, fmt.Sprintf("POSITION_QUEUE_SIZE: must be > 0, got %d", cfg.PositionQueueSize))
	}
	if len(cfg.BrokerBrokers) == 0 {
		*errs = append(*errs, "BROKER_BROKERS: must list at least one broker")
	}

	if cfg.DatabaseMaxConns <= 0 {
		*errs = append(*errs, fmt.Sprintf("DATABASE_MAX_CONNS: must be > 0, got %d", cfg.DatabaseMaxConns))
	}
	switch {
	case cfg.DatabaseMinConns < 0:
		*errs = append(*errs, fmt.Sprintf("DATABASE_MIN_CONNS: must be >= 0, got %d", cfg.DatabaseMinConns))
	case cfg.DatabaseMaxConns > 0 && cfg.DatabaseMinConns > cfg.DatabaseMaxConns:
		*errs = append(*errs, fmt.Sprintf(
			"DATABASE_MIN_CONNS: must be <= DATABASE_MAX_CONNS (%d), got %d",
			cfg.DatabaseMaxConns, cfg.DatabaseMinConns))
	}
}

func getEnvDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func parseLogLevel(v string, errs *[]string) slog.Level {
	var level slog.Level
	if err := level.UnmarshalText([]byte(v)); err != nil {
		*errs = append(*errs, fmt.Sprintf("LOG_LEVEL: invalid level %q: %v", v, err))
		return slog.LevelInfo
	}
	return level
}

func getDurationDefault(key string, def time.Duration, errs *[]string) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		*errs = append(*errs, fmt.Sprintf("%s: invalid duration %q: %v", key, v, err))
		return def
	}
	return d
}

func getIntDefault(key string, def int, errs *[]string) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		*errs = append(*errs, fmt.Sprintf("%s: invalid int %q: %v", key, v, err))
		return def
	}
	return n
}

func mustStringList(key string, errs *[]string) []string {
	v := os.Getenv(key)
	if v == "" {
		*errs = append(*errs, fmt.Sprintf("%s is required", key))
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func mustString(key string, errs *[]string) string {
	v := os.Getenv(key)
	if v == "" {
		*errs = append(*errs, fmt.Sprintf("%s is required", key))
	}
	return v
}

func mustDuration(key string, errs *[]string) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		*errs = append(*errs, fmt.Sprintf("%s is required", key))
		return 0
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		*errs = append(*errs, fmt.Sprintf("%s: invalid duration %q: %v", key, v, err))
	}
	return d
}

func mustInt32(key string, errs *[]string) int32 {
	v := os.Getenv(key)
	if v == "" {
		*errs = append(*errs, fmt.Sprintf("%s is required", key))
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		*errs = append(*errs, fmt.Sprintf("%s: invalid int32 %q: %v", key, v, err))
		return 0
	}
	return int32(n) //nolint:gosec // ParseInt с bitSize=32 гарантирует диапазон int32
}
