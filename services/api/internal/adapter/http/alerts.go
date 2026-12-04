package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	alertWindow  = 5 * time.Minute
	alertTimeout = 3 * time.Second
)

// AlertPayload 是 5xx 告警发往 webhook 的 JSON 正文；text 让 Slack incoming webhook 直接可读。
type AlertPayload struct {
	Text      string `json:"text"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Status    int    `json:"status"`
	RequestID string `json:"request_id"`
}

// AlertConfig 是告警发送端配置。
type AlertConfig struct {
	WebhookURL string
	Logger     *slog.Logger
}

// AlertNotifier 在 5xx 响应后异步发送告警，同一 method、path、status 在窗口内只发一次。
type AlertNotifier struct {
	webhookURL string
	logger     *slog.Logger
	client     *http.Client
	now        func() time.Time
	window     time.Duration
	send       func(context.Context, AlertPayload) error
	async      func(func())

	mu       sync.Mutex
	lastSent map[string]time.Time
}

// NewAlertNotifier 创建告警发送端；webhook 为空时只写结构化日志。
func NewAlertNotifier(cfg AlertConfig) *AlertNotifier {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	notifier := &AlertNotifier{
		webhookURL: cfg.WebhookURL,
		logger:     logger,
		client:     &http.Client{Timeout: alertTimeout},
		now:        time.Now,
		window:     alertWindow,
		lastSent:   make(map[string]time.Time),
		async:      func(fn func()) { go fn() },
	}
	notifier.send = notifier.post
	return notifier
}

// Middleware 记录 5xx 响应并在配置了 webhook 时触发告警。
func (n *AlertNotifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		if recorder.status < http.StatusInternalServerError {
			return
		}
		n.report(AlertPayload{
			Method:    r.Method,
			Path:      r.URL.Path,
			Status:    recorder.status,
			RequestID: requestIDFrom(r.Context()),
		})
	})
}

func (n *AlertNotifier) report(payload AlertPayload) {
	n.logger.ErrorContext(context.Background(), "http 5xx",
		"method", payload.Method,
		"path", payload.Path,
		"status", payload.Status,
		"request_id", payload.RequestID,
	)
	if n.webhookURL == "" || !n.claim(payload) {
		return
	}
	payload.Text = fmt.Sprintf(
		"lunyu-api %s %s -> %d (request_id=%s)",
		payload.Method, payload.Path, payload.Status, payload.RequestID,
	)
	n.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), alertTimeout)
		defer cancel()
		if err := n.send(ctx, payload); err != nil {
			n.logger.WarnContext(ctx, "send alert failed", "error", n.mask(err))
		}
	})
}

func (n *AlertNotifier) claim(payload AlertPayload) bool {
	key := fmt.Sprintf("%s %s %d", payload.Method, payload.Path, payload.Status)
	now := n.now()
	n.mu.Lock()
	defer n.mu.Unlock()
	for oldKey, sentAt := range n.lastSent {
		if now.Sub(sentAt) >= n.window {
			delete(n.lastSent, oldKey)
		}
	}
	if sentAt, ok := n.lastSent[key]; ok && now.Sub(sentAt) < n.window {
		return false
	}
	n.lastSent[key] = now
	return true
}

func (n *AlertNotifier) post(ctx context.Context, payload AlertPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode alert: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.webhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build alert request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("post alert: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned %s", resp.Status)
	}
	return nil
}

func (n *AlertNotifier) mask(err error) string {
	if n.webhookURL == "" {
		return err.Error()
	}
	return strings.ReplaceAll(err.Error(), n.webhookURL, "[webhook]")
}
