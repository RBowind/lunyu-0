// Command lunyu-api 是服务端唯一装配根：读配置、连库、装配用例与路由、处理信号。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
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
	walletapp "lunyu/internal/app/wallet"
	"lunyu/internal/platform/clock"
	"lunyu/internal/platform/config"
	"lunyu/internal/platform/database"
)

func main() {
	if err := mainErr(); err != nil {
		slog.Error("lunyu-api stopped", "error", err)
		os.Exit(1)
	}
}

func mainErr() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	deps := runner{
		loadConfig: config.Load,
		migrate:    migrateDatabase,
		serve:      serveHTTP,
	}
	return run(ctx, os.Args[1:], deps)
}

type options struct {
	migrateOnly bool
}

type runner struct {
	loadConfig func() (config.Config, error)
	migrate    func(context.Context, config.Config, *slog.Logger) error
	serve      func(context.Context, config.Config, *slog.Logger) error
}

func run(ctx context.Context, args []string, deps runner) error {
	opts, err := parseOptions(args)
	if err != nil {
		return err
	}
	cfg, err := deps.loadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	if opts.migrateOnly {
		return deps.migrate(ctx, cfg, logger)
	}
	return deps.serve(ctx, cfg, logger)
}

func parseOptions(args []string) (options, error) {
	var opts options
	flags := flag.NewFlagSet("lunyu-api", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&opts.migrateOnly, "migrate-only", false, "apply database migrations and exit")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() != 0 {
		return options{}, fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	return opts, nil
}

func migrateDatabase(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	pool, err := database.Open(ctx, cfg.Database, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := postgres.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	logger.Info("database migrated")
	return nil
}

func serveHTTP(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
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
	walletRepository := postgres.NewWalletRepository(pool)
	billing := walletBilling{
		affordable: walletapp.NewCheckAffordable(walletRepository),
		charge:     walletapp.NewChargeAnswer(walletRepository),
		balance:    walletapp.NewReadBalance(walletRepository),
	}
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
	streamConfig := conversationapp.StreamConfig{
		Logger:            logger,
		FirstTokenTimeout: cfg.LLM.FirstTokenTimeout,
		TotalTimeout:      cfg.LLM.TotalTimeout,
	}
	conversationUseCases := apihandler.ConversationUseCases{
		Open:     conversationapp.NewOpenConversation(conversationRepository, conversationSages, clock.System{}),
		Messages: conversationapp.NewListMessages(conversationRepository),
		Rounds: conversationapp.NewStartRound(
			conversationRepository, conversationSages, accountRepository, billing,
			generator, generator, clock.System{}, guestQuota, streamConfig,
		),
		Continue: conversationapp.NewContinueRound(
			conversationRepository, conversationSages, billing, generator, clock.System{}, streamConfig,
		),
	}
	ensureAccount := accountapp.NewEnsureAccount(accountRepository, clock.System{})
	accountUseCases := apihandler.AccountUseCases{
		Ensure:   ensureAccount,
		Complete: accountapp.NewCompleteProfile(accountRepository, clock.System{}),
		Claim:    accountapp.NewClaimGuest(accountRepository),
	}
	codeUseCases := apihandler.CodeUseCases{
		Redeem: walletapp.NewRedeemCode(
			walletRepository, accountEnsurer{useCase: ensureAccount}, clock.System{},
		),
	}

	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: apihandler.NewServerWithAccounts(
			useCase, pool, conversationUseCases, accountUseCases, guestRemaining, codeUseCases, logger,
		).WithDevAuth(cfg.DevAuth).WithAlerts(apihandler.NewAlertNotifier(apihandler.AlertConfig{
			WebhookURL: cfg.AlertWebhookURL,
			Logger:     logger,
		})).Handler(),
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

// walletBilling 把钱包上下文的用例接到会话上下文的端口上：开轮前判余额、首字时按条计费、轮末读余额。
type walletBilling struct {
	affordable *walletapp.CheckAffordable
	charge     *walletapp.ChargeAnswer
	balance    *walletapp.ReadBalance
}

func (b walletBilling) CanAfford(ctx context.Context, accountRef string) (bool, error) {
	return b.affordable.Execute(ctx, accountRef)
}

func (b walletBilling) ChargeAnswer(
	ctx context.Context,
	accountRef, roundID, messageID string,
	at time.Time,
) (bool, error) {
	result, err := b.charge.Execute(ctx, accountRef, roundID, messageID, at)
	if err != nil {
		return false, err
	}
	// 已计过费的应答按计费成功处理：流水已经在那里，本次不再扣。
	return result.Status != walletapp.ChargeInsufficient, nil
}

func (b walletBilling) Balance(ctx context.Context, accountRef string) (int64, error) {
	return b.balance.Execute(ctx, accountRef)
}

// accountEnsurer 把建账号用例收成兑换需要的账号标识，兑换前先保证账号与初始额度已落库。
type accountEnsurer struct {
	useCase *accountapp.EnsureAccount
}

func (e accountEnsurer) Ensure(ctx context.Context, accountRef string) (string, error) {
	result, err := e.useCase.Execute(ctx, accountRef)
	if err != nil {
		return "", err
	}
	return result.Account.ID, nil
}
