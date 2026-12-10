package main

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"lunyu/internal/platform/config"
)

func TestParseOptions(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		migrateOnly bool
		wantErr     bool
	}{
		{name: "default", args: nil},
		{name: "migrate only", args: []string{"-migrate-only"}, migrateOnly: true},
		{name: "migrate only long", args: []string{"--migrate-only"}, migrateOnly: true},
		{name: "unknown flag", args: []string{"-serve-only"}, wantErr: true},
		{name: "positional argument", args: []string{"extra"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, err := parseOptions(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatal("want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("parse options: %v", err)
			}
			if opts.migrateOnly != tt.migrateOnly {
				t.Fatalf("migrate only = %v, want %v", opts.migrateOnly, tt.migrateOnly)
			}
		})
	}
}

func TestRunMigrateOnlySkipsHTTP(t *testing.T) {
	want := config.Config{DatabaseURL: "postgres://example/db"}
	migrated := false
	served := false

	err := run(context.Background(), []string{"-migrate-only"}, runner{
		loadConfig: func() (config.Config, error) { return want, nil },
		migrate: func(_ context.Context, got config.Config, _ *slog.Logger) error {
			migrated = true
			if got.DatabaseURL != want.DatabaseURL {
				t.Fatalf("database url = %q, want %q", got.DatabaseURL, want.DatabaseURL)
			}
			return nil
		},
		serve: func(context.Context, config.Config, *slog.Logger) error {
			served = true
			return nil
		},
	})

	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !migrated {
		t.Fatal("migration path was not called")
	}
	if served {
		t.Fatal("HTTP path must not start in migrate-only mode")
	}
}

func TestRunServeSkipsMigration(t *testing.T) {
	migrated := false
	served := false

	err := run(context.Background(), nil, runner{
		loadConfig: func() (config.Config, error) { return config.Config{}, nil },
		migrate: func(context.Context, config.Config, *slog.Logger) error {
			migrated = true
			return nil
		},
		serve: func(context.Context, config.Config, *slog.Logger) error {
			served = true
			return nil
		},
	})

	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if migrated {
		t.Fatal("migration path must not run without -migrate-only")
	}
	if !served {
		t.Fatal("HTTP path was not called")
	}
}

func TestRunReturnsMigrationError(t *testing.T) {
	wantErr := errors.New("migration failed")

	err := run(context.Background(), []string{"-migrate-only"}, runner{
		loadConfig: func() (config.Config, error) { return config.Config{}, nil },
		migrate: func(context.Context, config.Config, *slog.Logger) error {
			return wantErr
		},
		serve: func(context.Context, config.Config, *slog.Logger) error {
			t.Fatal("HTTP path must not start")
			return nil
		},
	})

	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
}

func TestRunReturnsConfigError(t *testing.T) {
	wantErr := errors.New("bad config")

	err := run(context.Background(), nil, runner{
		loadConfig: func() (config.Config, error) { return config.Config{}, wantErr },
	})

	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
}
