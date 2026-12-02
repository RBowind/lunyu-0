package config_test

import (
	"testing"
	"time"

	"lunyu/internal/platform/config"
)

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("LUNYU_HTTP_ADDR", "127.0.0.1:18080")
	t.Setenv("LUNYU_DATABASE_URL", "postgres://example/db")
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
