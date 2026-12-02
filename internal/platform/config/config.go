// Package config 从环境变量读取并校验服务配置。
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"
)

// Config 是服务启动所需的全部配置。
type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	CatalogCacheTTL time.Duration
	AutoMigrate     bool
	LogLevel        slog.Level
	Database        Database
}

// Database 是连接池参数。
type Database struct {
	MaxConns          int32
	MinConns          int32
	MaxConnLifetime   time.Duration
	HealthCheckPeriod time.Duration
}

// Load 读取环境变量；必填项缺失或取值非法时返回错误。
func Load() (Config, error) {
	httpAddr := os.Getenv("LUNYU_HTTP_ADDR")
	if httpAddr == "" {
		return Config{}, fmt.Errorf("LUNYU_HTTP_ADDR is required")
	}
	databaseURL := os.Getenv("LUNYU_DATABASE_URL")
	if databaseURL == "" {
		return Config{}, fmt.Errorf("LUNYU_DATABASE_URL is required")
	}

	cacheTTL, err := durationEnv("LUNYU_CATALOG_CACHE_TTL", 5*time.Minute)
	if err != nil {
		return Config{}, err
	}
	if cacheTTL <= 0 {
		return Config{}, fmt.Errorf("LUNYU_CATALOG_CACHE_TTL must be positive")
	}
	autoMigrate, err := boolEnv("LUNYU_AUTO_MIGRATE", false)
	if err != nil {
		return Config{}, err
	}
	logLevel, err := logLevelEnv("LUNYU_LOG_LEVEL", slog.LevelInfo)
	if err != nil {
		return Config{}, err
	}
	maxConns, err := intEnv("LUNYU_DB_MAX_CONNS", 10)
	if err != nil {
		return Config{}, err
	}
	minConns, err := intEnv("LUNYU_DB_MIN_CONNS", 2)
	if err != nil {
		return Config{}, err
	}
	if maxConns < 1 || minConns < 0 || minConns > maxConns {
		return Config{}, fmt.Errorf("LUNYU_DB_MAX_CONNS and LUNYU_DB_MIN_CONNS are inconsistent")
	}
	maxLifetime, err := durationEnv("LUNYU_DB_MAX_CONN_LIFETIME", 30*time.Minute)
	if err != nil {
		return Config{}, err
	}
	healthCheck, err := durationEnv("LUNYU_DB_HEALTH_CHECK_PERIOD", time.Minute)
	if err != nil {
		return Config{}, err
	}
	if maxLifetime <= 0 || healthCheck <= 0 {
		return Config{}, fmt.Errorf("database lifetimes must be positive")
	}

	return Config{
		HTTPAddr:        httpAddr,
		DatabaseURL:     databaseURL,
		CatalogCacheTTL: cacheTTL,
		AutoMigrate:     autoMigrate,
		LogLevel:        logLevel,
		Database: Database{
			MaxConns:          int32(maxConns),
			MinConns:          int32(minConns),
			MaxConnLifetime:   maxLifetime,
			HealthCheckPeriod: healthCheck,
		},
	}, nil
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return value, nil
}

func boolEnv(key string, fallback bool) (bool, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s: %w", key, err)
	}
	return value, nil
}

func intEnv(key string, fallback int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return value, nil
}

func logLevelEnv(key string, fallback slog.Level) (slog.Level, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(raw)); err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return level, nil
}
