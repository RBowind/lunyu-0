// Command lunyu-api 是服务端唯一装配根：读配置、连库、装配用例与路由、处理信号。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	apihandler "lunyu/internal/adapter/http"
	"lunyu/internal/adapter/llm/fake"
	"lunyu/internal/adapter/memory"
	"lunyu/internal/adapter/postgres"
	accountapp "lunyu/internal/app/account"
	app "lunyu/internal/app/catalog"
	conversationapp "lunyu/internal/app/conversation"
	"lunyu/internal/platform/clock"
	"lunyu/internal/platform/config"
	"lunyu/internal/platform/database"
)

func main() {
	if err := run(); err != nil {
		slog.Error("lunyu-api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.Database, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if cfg.AutoMigrate {
		if err := postgres.Migrate(ctx, pool); err != nil {
			return fmt.Errorf("migrate database: %w", err)
		}
		logger.Info("database migrated")
	}

	cache, err := memory.NewCatalogCache(cfg.CatalogCacheTTL, clock.System{})
	if err != nil {
		return fmt.Errorf("create catalog cache: %w", err)
	}
	useCase := app.NewListSages(postgres.NewSageRepository(pool), cache)

	conversationRepository := postgres.NewConversationRepository(pool)
	accountRepository := postgres.NewAccountRepository(pool)
	conversationSages := postgres.NewConversationSageDirectory(pool)
	guestQuotaRepository := postgres.NewGuestQuotaRepository(pool)
	guestQuota := conversationapp.NewGuestRoundQuota(guestQuotaRepository, clock.System{})
	guestRemaining := conversationapp.NewGuestRemaining(guestQuotaRepository, clock.System{})
	generator := fake.New(fake.Config{
		FirstTokenDelay: cfg.LLM.FirstTokenDelay,
		CutAfterChars:   cfg.LLM.CutAfterChars,
		Empty:           cfg.LLM.Empty,
		MatchEmpty:      cfg.LLM.MatchEmpty,
	})
	conversationUseCases := apihandler.ConversationUseCases{
		Open:     conversationapp.NewOpenConversation(conversationRepository, conversationSages, clock.System{}),
		Messages: conversationapp.NewListMessages(conversationRepository),
		Rounds: conversationapp.NewStartRound(
			conversationRepository, conversationSages, accountRepository, generator, generator, clock.System{}, guestQuota,
		),
		Continue: conversationapp.NewContinueRound(conversationRepository, conversationSages, generator, clock.System{}),
	}
	accountUseCases := apihandler.AccountUseCases{
		Ensure:   accountapp.NewEnsureAccount(accountRepository, clock.System{}),
		Complete: accountapp.NewCompleteProfile(accountRepository, clock.System{}),
		Claim:    accountapp.NewClaimGuest(accountRepository),
	}

	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: apihandler.NewServerWithAccounts(
			useCase, pool, conversationUseCases, accountUseCases, guestRemaining, logger,
		).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("lunyu-api listening", "addr", cfg.HTTPAddr)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve http: %w", err)
	case <-ctx.Done():
		logger.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http: %w", err)
	}
	return nil
}
