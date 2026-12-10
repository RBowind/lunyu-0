package config_test

import (
	"log/slog"
	"testing"
	"time"

	"lunyu/internal/platform/config"
)

func setRequired(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"LUNYU_CATALOG_CACHE_TTL",
		"LUNYU_AUTO_MIGRATE",
		"LUNYU_DEV_AUTH",
		"LUNYU_LOG_LEVEL",
		"LUNYU_DB_MAX_CONNS",
		"LUNYU_DB_MIN_CONNS",
		"LUNYU_DB_MAX_CONN_LIFETIME",
		"LUNYU_DB_HEALTH_CHECK_PERIOD",
		"LUNYU_LLM",
		"LUNYU_FAKE_FIRST_TOKEN_DELAY",
		"LUNYU_FAKE_CUT_AFTER_CHARS",
		"LUNYU_FAKE_EMPTY",
		"LUNYU_FAKE_MATCH_EMPTY",
		"LUNYU_LLM_FIRST_TOKEN_TIMEOUT",
		"LUNYU_LLM_TOTAL_TIMEOUT",
		"ALERT_WEBHOOK_URL",
		"DATABASE_URL",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("LUNYU_HTTP_ADDR", "127.0.0.1:18080")
	t.Setenv("LUNYU_DATABASE_URL", "postgres://example/db")
}

func TestLoadRequiresHTTPAddress(t *testing.T) {
	setRequired(t)
	t.Setenv("LUNYU_HTTP_ADDR", "")

	if _, err := config.Load(); err == nil {
		t.Fatal("want an error when LUNYU_HTTP_ADDR is absent")
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	setRequired(t)
	t.Setenv("LUNYU_DATABASE_URL", "")

	if _, err := config.Load(); err == nil {
		t.Fatal("want an error when LUNYU_DATABASE_URL is absent")
	}
}

func TestLoadFallsBackToDatabaseURL(t *testing.T) {
	setRequired(t)
	t.Setenv("LUNYU_DATABASE_URL", "")
	t.Setenv("DATABASE_URL", "postgres://attached/db")

	cfg, err := config.Load()

	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.DatabaseURL != "postgres://attached/db" {
		t.Fatalf("database url = %q, want DATABASE_URL fallback", cfg.DatabaseURL)
	}
}

func TestLoadReadsAlertWebhookURL(t *testing.T) {
	setRequired(t)
	t.Setenv("ALERT_WEBHOOK_URL", "https://hooks.example.test/services/demo")

	cfg, err := config.Load()

	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.AlertWebhookURL != "https://hooks.example.test/services/demo" {
		t.Fatalf("alert webhook = %q", cfg.AlertWebhookURL)
	}
}

func TestLoadReadsOperationalSettings(t *testing.T) {
	setRequired(t)
	t.Setenv("LUNYU_CATALOG_CACHE_TTL", "30s")
	t.Setenv("LUNYU_AUTO_MIGRATE", "true")
	t.Setenv("LUNYU_LOG_LEVEL", "debug")
	t.Setenv("LUNYU_DB_MAX_CONNS", "12")
	t.Setenv("LUNYU_DB_MIN_CONNS", "3")
	t.Setenv("LUNYU_DB_MAX_CONN_LIFETIME", "20m")
	t.Setenv("LUNYU_DB_HEALTH_CHECK_PERIOD", "15s")

	cfg, err := config.Load()

	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.CatalogCacheTTL != 30*time.Second || !cfg.AutoMigrate {
		t.Fatalf("unexpected operational settings: %+v", cfg)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("log level = %s, want debug", cfg.LogLevel)
	}
	if cfg.Database.MaxConns != 12 || cfg.Database.MinConns != 3 {
		t.Fatalf("unexpected connection limits: %+v", cfg.Database)
	}
	if cfg.Database.MaxConnLifetime != 20*time.Minute ||
		cfg.Database.HealthCheckPeriod != 15*time.Second {
		t.Fatalf("unexpected database intervals: %+v", cfg.Database)
	}
}

func TestLoadDevAuthDefaultsOff(t *testing.T) {
	setRequired(t)

	cfg, err := config.Load()

	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.DevAuth {
		t.Fatal("dev auth must be off by default")
	}
}

func TestLoadReadsDevAuth(t *testing.T) {
	setRequired(t)
	t.Setenv("LUNYU_DEV_AUTH", "true")

	cfg, err := config.Load()

	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.DevAuth {
		t.Fatal("dev auth = false, want true")
	}
}

func TestLoadRejectsInvalidOperationalSettings(t *testing.T) {
	tests := []struct {
		name string
		key  string
		raw  string
	}{
		{name: "cache ttl syntax", key: "LUNYU_CATALOG_CACHE_TTL", raw: "soon"},
		{name: "cache ttl non-positive", key: "LUNYU_CATALOG_CACHE_TTL", raw: "0s"},
		{name: "auto migrate bool", key: "LUNYU_AUTO_MIGRATE", raw: "sure"},
		{name: "log level", key: "LUNYU_LOG_LEVEL", raw: "verbose"},
		{name: "max connections syntax", key: "LUNYU_DB_MAX_CONNS", raw: "many"},
		{name: "min connections syntax", key: "LUNYU_DB_MIN_CONNS", raw: "few"},
		{name: "max connections zero", key: "LUNYU_DB_MAX_CONNS", raw: "0"},
		{name: "min exceeds max", key: "LUNYU_DB_MIN_CONNS", raw: "11"},
		{name: "max lifetime syntax", key: "LUNYU_DB_MAX_CONN_LIFETIME", raw: "long"},
		{name: "max lifetime zero", key: "LUNYU_DB_MAX_CONN_LIFETIME", raw: "0s"},
		{name: "health check syntax", key: "LUNYU_DB_HEALTH_CHECK_PERIOD", raw: "often"},
		{name: "health check zero", key: "LUNYU_DB_HEALTH_CHECK_PERIOD", raw: "0s"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(tt.key, tt.raw)

			if _, err := config.Load(); err == nil {
				t.Fatalf("want an error for %s=%q", tt.key, tt.raw)
			}
		})
	}
}

func TestLoadRejectsInvalidFakeModelSettings(t *testing.T) {
	tests := []struct {
		name string
		key  string
		raw  string
	}{
		{name: "delay syntax", key: "LUNYU_FAKE_FIRST_TOKEN_DELAY", raw: "later"},
		{name: "cut syntax", key: "LUNYU_FAKE_CUT_AFTER_CHARS", raw: "half"},
		{name: "negative cut", key: "LUNYU_FAKE_CUT_AFTER_CHARS", raw: "-1"},
		{name: "empty bool", key: "LUNYU_FAKE_EMPTY", raw: "yes"},
		{name: "match empty bool", key: "LUNYU_FAKE_MATCH_EMPTY", raw: "no"},
		{name: "first token syntax", key: "LUNYU_LLM_FIRST_TOKEN_TIMEOUT", raw: "soon"},
		{name: "total syntax", key: "LUNYU_LLM_TOTAL_TIMEOUT", raw: "later"},
		{name: "total non-positive", key: "LUNYU_LLM_TOTAL_TIMEOUT", raw: "0s"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(tt.key, tt.raw)

			if _, err := config.Load(); err == nil {
				t.Fatalf("want an error for %s=%q", tt.key, tt.raw)
			}
		})
	}
}

func TestLoadFakeModelDefaults(t *testing.T) {
	setRequired(t)

	cfg, err := config.Load()

	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.LLM.Provider != "fake" {
		t.Fatalf("provider = %q, want fake", cfg.LLM.Provider)
	}
	if cfg.LLM.FirstTokenDelay != 400*time.Millisecond {
		t.Fatalf("first token delay = %s, want 400ms", cfg.LLM.FirstTokenDelay)
	}
	if cfg.LLM.CutAfterChars != 0 {
		t.Fatalf("cut after chars = %d, want 0", cfg.LLM.CutAfterChars)
	}
	if cfg.LLM.Empty {
		t.Fatal("empty = true, want false")
	}
	if cfg.LLM.MatchEmpty {
		t.Fatal("match empty = true, want false")
	}
	if cfg.LLM.FirstTokenTimeout != 30*time.Second {
		t.Fatalf("first token timeout = %s, want 30s", cfg.LLM.FirstTokenTimeout)
	}
	if cfg.LLM.TotalTimeout != 180*time.Second {
		t.Fatalf("total timeout = %s, want 180s", cfg.LLM.TotalTimeout)
	}
}

func TestLoadReadsStreamTimeouts(t *testing.T) {
	setRequired(t)
	t.Setenv("LUNYU_LLM_FIRST_TOKEN_TIMEOUT", "2s")
	t.Setenv("LUNYU_LLM_TOTAL_TIMEOUT", "45s")

	cfg, err := config.Load()

	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.LLM.FirstTokenTimeout != 2*time.Second || cfg.LLM.TotalTimeout != 45*time.Second {
		t.Fatalf("unexpected stream timeouts: %+v", cfg.LLM)
	}
}

func TestLoadRejectsNonPositiveStreamTimeout(t *testing.T) {
	setRequired(t)
	t.Setenv("LUNYU_LLM_FIRST_TOKEN_TIMEOUT", "0s")

	if _, err := config.Load(); err == nil {
		t.Fatal("want an error for a non-positive first token timeout")
	}
}

func TestLoadReadsFakeModelSwitches(t *testing.T) {
	setRequired(t)
	t.Setenv("LUNYU_FAKE_FIRST_TOKEN_DELAY", "50ms")
	t.Setenv("LUNYU_FAKE_CUT_AFTER_CHARS", "40")
	t.Setenv("LUNYU_FAKE_EMPTY", "true")
	t.Setenv("LUNYU_FAKE_MATCH_EMPTY", "true")

	cfg, err := config.Load()

	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.LLM.FirstTokenDelay != 50*time.Millisecond || cfg.LLM.CutAfterChars != 40 || !cfg.LLM.Empty || !cfg.LLM.MatchEmpty {
		t.Fatalf("unexpected fake switches: %+v", cfg.LLM)
	}
}

func TestLoadRejectsUnknownModelProvider(t *testing.T) {
	setRequired(t)
	t.Setenv("LUNYU_LLM", "real")

	if _, err := config.Load(); err == nil {
		t.Fatal("want an error for an unsupported provider")
	}
}

func TestLoadRejectsNegativeFakeDelay(t *testing.T) {
	setRequired(t)
	t.Setenv("LUNYU_FAKE_FIRST_TOKEN_DELAY", "-1s")

	if _, err := config.Load(); err == nil {
		t.Fatal("want an error for a negative delay")
	}
}
