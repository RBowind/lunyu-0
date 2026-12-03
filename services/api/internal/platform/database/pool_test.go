package database_test

import (
	"os"
	"testing"
	"time"

	"lunyu/internal/platform/config"
	"lunyu/internal/platform/database"
)

func poolConfig() config.Database {
	return config.Database{
		MaxConns:          2,
		MinConns:          0,
		MaxConnLifetime:   time.Minute,
		HealthCheckPeriod: time.Minute,
	}
}

func TestOpenRejectsInvalidURL(t *testing.T) {
	if _, err := database.Open(t.Context(), poolConfig(), "://not-a-url"); err == nil {
		t.Fatal("want an error for an invalid database URL")
	}
}

func TestOpenReportsPingFailure(t *testing.T) {
	_, err := database.Open(
		t.Context(),
		poolConfig(),
		"postgres://born@127.0.0.1:1/lunyu_test?sslmode=disable&connect_timeout=1",
	)
	if err == nil {
		t.Fatal("want an error when the database cannot be reached")
	}
}

func TestOpenConnectsWhenTestDatabaseIsConfigured(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	pool, err := database.Open(t.Context(), poolConfig(), url)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(pool.Close)
}
