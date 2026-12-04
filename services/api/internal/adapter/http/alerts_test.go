package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testLogger(output *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(output, nil))
}

func alertRequest(path, requestID string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	return req.WithContext(context.WithValue(req.Context(), requestIDKey{}, requestID))
}

func TestAlertMiddlewarePostsPayload(t *testing.T) {
	var payload AlertPayload
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content type = %q, want application/json", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(webhook.Close)

	notifier := NewAlertNotifier(AlertConfig{
		WebhookURL: webhook.URL,
		Logger:     testLogger(&bytes.Buffer{}),
	})
	notifier.async = func(fn func()) { fn() }

	response := httptest.NewRecorder()
	notifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})).ServeHTTP(response, alertRequest("/api/v1/rounds", "req-123"))

	if response.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", response.Code)
	}
	if payload.Method != http.MethodGet || payload.Path != "/api/v1/rounds" ||
		payload.Status != http.StatusBadGateway || payload.RequestID != "req-123" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if !strings.Contains(payload.Text, "lunyu-api GET /api/v1/rounds -> 502") {
		t.Fatalf("text = %q", payload.Text)
	}
}

func TestAlertSendFailureDoesNotAffectResponse(t *testing.T) {
	var logs bytes.Buffer
	notifier := NewAlertNotifier(AlertConfig{
		WebhookURL: "https://hooks.example.test/demo",
		Logger:     testLogger(&logs),
	})
	notifier.async = func(fn func()) { fn() }
	notifier.send = func(context.Context, AlertPayload) error {
		return errors.New("webhook unavailable")
	}

	response := httptest.NewRecorder()
	notifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	})).ServeHTTP(response, alertRequest("/api/v1/codes/redeem", "req-err"))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if response.Body.String() != "boom" {
		t.Fatalf("body = %q, want boom", response.Body.String())
	}
	if !strings.Contains(logs.String(), "send alert failed") {
		t.Fatalf("missing send failure log: %s", logs.String())
	}
}

func TestAlertDeduplicatesWithinWindow(t *testing.T) {
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	notifier := NewAlertNotifier(AlertConfig{
		WebhookURL: "https://hooks.example.test/demo",
		Logger:     testLogger(&bytes.Buffer{}),
	})
	notifier.async = func(fn func()) { fn() }
	notifier.now = func() time.Time { return now }
	sent := 0
	notifier.send = func(context.Context, AlertPayload) error {
		sent++
		return nil
	}
	handler := notifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), alertRequest("/api/v1/rounds", "req-1"))
	handler.ServeHTTP(httptest.NewRecorder(), alertRequest("/api/v1/rounds", "req-2"))
	if sent != 1 {
		t.Fatalf("sent = %d after two failures, want 1", sent)
	}

	now = now.Add(5 * time.Minute)
	handler.ServeHTTP(httptest.NewRecorder(), alertRequest("/api/v1/rounds", "req-3"))
	if sent != 2 {
		t.Fatalf("sent = %d after window, want 2", sent)
	}

	handler.ServeHTTP(httptest.NewRecorder(), alertRequest("/api/v1/other", "req-4"))
	if sent != 3 {
		t.Fatalf("sent = %d for another path, want 3", sent)
	}
}

func TestAlertWithoutWebhookOnlyLogs(t *testing.T) {
	var logs bytes.Buffer
	notifier := NewAlertNotifier(AlertConfig{Logger: testLogger(&logs)})
	notifier.async = func(fn func()) { fn() }
	sent := false
	notifier.send = func(context.Context, AlertPayload) error {
		sent = true
		return nil
	}

	response := httptest.NewRecorder()
	notifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})).ServeHTTP(response, alertRequest("/api/v1/sages", "req-log"))

	if sent {
		t.Fatal("webhook must not be called without a URL")
	}
	logged := logs.String()
	if !strings.Contains(logged, `"msg":"http 5xx"`) || !strings.Contains(logged, `"status":503`) {
		t.Fatalf("unexpected log: %s", logged)
	}
}

func TestAlertIgnoresNon5xx(t *testing.T) {
	notifier := NewAlertNotifier(AlertConfig{
		WebhookURL: "https://hooks.example.test/demo",
		Logger:     testLogger(&bytes.Buffer{}),
	})
	notifier.async = func(fn func()) { fn() }
	sent := false
	notifier.send = func(context.Context, AlertPayload) error {
		sent = true
		return nil
	}

	notifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})).ServeHTTP(httptest.NewRecorder(), alertRequest("/missing", "req-404"))

	if sent {
		t.Fatal("4xx responses must not alert")
	}
}
