// Package config 从环境变量读取并校验服务配置。
package config

import (
	"fmt"
	"log/slog"
	"math"
	"os"
	"strconv"
	"time"
)

// Config 是服务启动所需的全部配置。
type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	AlertWebhookURL string
	CatalogCacheTTL time.Duration
	AutoMigrate     bool
	DevAuth         bool
	LogLevel        slog.Level
	Database        Database
	LLM             LLM
}

// LLM 是模型端口的选择、假实现开关与流式生成的超时。
type LLM struct {
	Provider          string
	FirstTokenDelay   time.Duration
	CutAfterChars     int
	Empty             bool
	MatchEmpty        bool
	FirstTokenTimeout time.Duration
	TotalTimeout      time.Duration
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
		databaseURL = os.Getenv("DATABASE_URL")
	}
	if databaseURL == "" {
		return Config{}, fmt.Errorf("LUNYU_DATABASE_URL or DATABASE_URL is required")
	}

	cacheTTL, err := durationEnv("LUNYU_CATALOG_CACHE_TTL", 5*time.Minute)
	if err != nil {
		return Config{}, err
	}
	if cacheTTL <= 0 {
		return Config{}, fmt.Errorf("LUNYU_CATALOG_CACHE_TTL must be positive")
	}
	autoMigrate, err := boolEnv("LUNYU_AUTO_MIGRATE")
	if err != nil {
		return Config{}, err
	}
	devAuth, err := boolEnv("LUNYU_DEV_AUTH")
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
	if maxConns > math.MaxInt32 {
		return Config{}, fmt.Errorf("LUNYU_DB_MAX_CONNS must not exceed %d", math.MaxInt32)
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

	llm, err := loadLLM()
	if err != nil {
		return Config{}, err
	}

	return Config{
		HTTPAddr:        httpAddr,
		DatabaseURL:     databaseURL,
		AlertWebhookURL: os.Getenv("ALERT_WEBHOOK_URL"),
		CatalogCacheTTL: cacheTTL,
		AutoMigrate:     autoMigrate,
		DevAuth:         devAuth,
		LogLevel:        logLevel,
		Database: Database{
			// #nosec G115 -- 上面已校验 maxConns 不超过 math.MaxInt32
			MaxConns: int32(maxConns),
			// #nosec G115 -- 上面已校验 minConns 不超过 maxConns
			MinConns:          int32(minConns),
			MaxConnLifetime:   maxLifetime,
			HealthCheckPeriod: healthCheck,
		},
		LLM: llm,
	}, nil
}

func loadLLM() (LLM, error) {
	provider := os.Getenv("LUNYU_LLM")
	if provider == "" {
		provider = "fake"
	}
	if provider != "fake" {
		return LLM{}, fmt.Errorf("LUNYU_LLM must be fake for now, got %q", provider)
	}
	firstTokenDelay, err := durationEnv("LUNYU_FAKE_FIRST_TOKEN_DELAY", 400*time.Millisecond)
	if err != nil {
		return LLM{}, err
	}
	if firstTokenDelay < 0 {
		return LLM{}, fmt.Errorf("LUNYU_FAKE_FIRST_TOKEN_DELAY must not be negative")
	}
	cutAfterChars, err := intEnv("LUNYU_FAKE_CUT_AFTER_CHARS", 0)
	if err != nil {
		return LLM{}, err
	}
	if cutAfterChars < 0 {
		return LLM{}, fmt.Errorf("LUNYU_FAKE_CUT_AFTER_CHARS must not be negative")
	}
	empty, err := boolEnv("LUNYU_FAKE_EMPTY")
	if err != nil {
		return LLM{}, err
	}
	matchEmpty, err := boolEnv("LUNYU_FAKE_MATCH_EMPTY")
	if err != nil {
		return LLM{}, err
	}
	firstTokenTimeout, err := durationEnv("LUNYU_LLM_FIRST_TOKEN_TIMEOUT", 30*time.Second)
	if err != nil {
		return LLM{}, err
	}
	if firstTokenTimeout <= 0 {
		return LLM{}, fmt.Errorf("LUNYU_LLM_FIRST_TOKEN_TIMEOUT must be positive")
	}
	totalTimeout, err := durationEnv("LUNYU_LLM_TOTAL_TIMEOUT", 180*time.Second)
	if err != nil {
		return LLM{}, err
	}
	if totalTimeout <= 0 {
		return LLM{}, fmt.Errorf("LUNYU_LLM_TOTAL_TIMEOUT must be positive")
	}
	return LLM{
		Provider:          provider,
		FirstTokenDelay:   firstTokenDelay,
		CutAfterChars:     cutAfterChars,
		Empty:             empty,
		MatchEmpty:        matchEmpty,
		FirstTokenTimeout: firstTokenTimeout,
		TotalTimeout:      totalTimeout,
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

func boolEnv(key string) (bool, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return false, nil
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
