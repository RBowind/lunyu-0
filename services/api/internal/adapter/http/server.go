// Package http 提供目录接口的 HTTP 适配层，只做协议转换与错误码映射。
package http

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"time"

	accountapp "lunyu/internal/app/account"
	app "lunyu/internal/app/catalog"
	conversationapp "lunyu/internal/app/conversation"
	walletapp "lunyu/internal/app/wallet"
)

// DirectoryLister 是取目录用例在 HTTP 层的消费方接口。
type DirectoryLister interface {
	Execute(ctx context.Context) (app.Directory, error)
}

// ReadyChecker 报告数据库是否可用。
type ReadyChecker interface {
	Ping(ctx context.Context) error
}

// ConversationUseCases 是会话上下文在 HTTP 层的入口。
type ConversationUseCases struct {
	Open     *conversationapp.OpenConversation
	Messages *conversationapp.ListMessages
	Rounds   *conversationapp.StartRound
	Continue *conversationapp.ContinueRound
}

// AccountUseCases 是账号上下文在 HTTP 层的入口。
type AccountUseCases struct {
	Ensure   *accountapp.EnsureAccount
	Complete *accountapp.CompleteProfile
	Claim    *accountapp.ClaimGuest
}

// CodeUseCases 是补额码兑换在 HTTP 层的入口。
type CodeUseCases struct {
	Redeem  *walletapp.RedeemCode
	Limiter *RedeemLimiter
}

// Server 持有路由、用例与日志。
type Server struct {
	lister        DirectoryLister
	ready         ReadyChecker
	conversations *ConversationUseCases
	accounts      *AccountUseCases
	guestQuota    GuestQuota
	codes         *CodeUseCases
	redeemLimiter *RedeemLimiter
	logger        *slog.Logger
	alerts        *AlertNotifier
	devAuth       bool
}

// NewServer 装配目录接口。
func NewServer(lister DirectoryLister, ready ReadyChecker, logger *slog.Logger) *Server {
	return &Server{lister: lister, ready: ready, logger: logger}
}

// NewServerWithConversations 在目录接口之外装配会话接口。
func NewServerWithConversations(
	lister DirectoryLister,
	ready ReadyChecker,
	conversations ConversationUseCases,
	logger *slog.Logger,
) *Server {
	return &Server{lister: lister, ready: ready, conversations: &conversations, logger: logger}
}

// NewServerWithAccounts 在目录与会话接口之外装配 /me 系列。
func NewServerWithAccounts(
	lister DirectoryLister,
	ready ReadyChecker,
	conversations ConversationUseCases,
	accounts AccountUseCases,
	quota GuestQuota,
	codes CodeUseCases,
	logger *slog.Logger,
) *Server {
	limiter := codes.Limiter
	if limiter == nil {
		limiter = NewRedeemLimiter(defaultRedeemPerAccount, defaultRedeemPerIP, redeemWindow, nil)
	}
	return &Server{
		lister: lister, ready: ready, conversations: &conversations,
		accounts: &accounts, guestQuota: quota, codes: &codes, redeemLimiter: limiter,
		logger: logger,
	}
}

// WithAlerts 装上 5xx 告警中间件。
func (s *Server) WithAlerts(notifier *AlertNotifier) *Server {
	s.alerts = notifier
	return s
}

// WithDevAuth 控制是否接受 `Bearer dev:<accountRef>` 开发凭证。
func (s *Server) WithDevAuth(enabled bool) *Server {
	s.devAuth = enabled
	return s
}

// Handler 返回带请求标识与访问日志的完整路由。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/sages", s.listSages)
	if s.conversations != nil {
		mux.HandleFunc("POST /api/v1/conversations", s.openConversation)
		mux.HandleFunc("GET /api/v1/conversations/{id}/messages", s.listMessages)
		mux.HandleFunc("POST /api/v1/conversations/{id}/rounds", s.startRound)
		if s.conversations.Continue != nil {
			mux.HandleFunc("POST /api/v1/rounds/{id}/continue", s.continueRound)
		}
	}
	if s.accounts != nil {
		mux.HandleFunc("GET /api/v1/me", s.currentUser)
		mux.HandleFunc("POST /api/v1/me/profile", s.saveProfile)
		if s.accounts.Claim != nil {
			mux.HandleFunc("POST /api/v1/me/claim-guest", s.claimGuest)
		}
	}
	if s.codes != nil && s.codes.Redeem != nil {
		mux.HandleFunc("POST /api/v1/codes/redeem", s.redeemCode)
	}
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /healthz", s.liveness)
	mux.HandleFunc("GET /livez", s.liveness)
	mux.HandleFunc("GET /readyz", s.readiness)
	var handler http.Handler = mux
	if s.alerts != nil {
		handler = s.alerts.Middleware(handler)
	}
	return s.withRequestID(s.withAccessLog(handler))
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
}

func (s *Server) liveness(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
}

func (s *Server) readiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.ready.Ping(ctx); err != nil {
		s.logger.WarnContext(ctx, "database not ready", "request_id", requestIDFrom(ctx), "error", err)
		writeJSON(w, http.StatusServiceUnavailable, statusResponse{Status: "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
}

type statusResponse struct {
	Status string `json:"status"`
}

type requestIDKey struct{}

func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func (s *Server) withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := rand.Text()
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Flush 让事件流可以逐帧送达。
func (r *statusRecorder) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Unwrap 让 http.ResponseController 穿过包装层拿到原始写入端。
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (s *Server) withAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		s.logger.InfoContext(r.Context(), "http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", requestIDFrom(r.Context()),
		)
	})
}
