package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	apihandler "lunyu/internal/adapter/http"
	"lunyu/internal/adapter/llm/fake"
	"lunyu/internal/adapter/memory"
	"lunyu/internal/adapter/postgres"
	accountapp "lunyu/internal/app/account"
	catalogapp "lunyu/internal/app/catalog"
	conversationapp "lunyu/internal/app/conversation"
	walletapp "lunyu/internal/app/wallet"
	"lunyu/internal/platform/clock"
)

// schema 是本套集成测试专用的库内 schema：与存储层集成测试各占一处，
// 两套用例并行跑时不会互相把对方的表删掉。
const schema = "lunyu_integration"

func TestAPIIntegration(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "HTTP 接口与真实数据库集成")
}

var pool *pgxpool.Pool

var _ = BeforeSuite(func() {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://born@127.0.0.1:5432/lunyu_test?sslmode=disable"
	}
	config, err := pgxpool.ParseConfig(url)
	Expect(err).NotTo(HaveOccurred())
	// 这套用例会反复重建 schema：库名不以 _test 或 _fix 结尾时直接拒绝，避免误清开发库。
	Expect(testDatabaseName(config.ConnConfig.Database)).To(BeTrue(),
		"TEST_DATABASE_URL 的库名必须带 _test 后缀或 _fix 段，当前是 %q", config.ConnConfig.Database)
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err = pgxpool.NewWithConfig(context.Background(), config)
	Expect(err).NotTo(HaveOccurred())
	Expect(pool.Ping(context.Background())).To(Succeed())
	_, err = pool.Exec(context.Background(), "create schema if not exists "+schema)
	Expect(err).NotTo(HaveOccurred())
})

var _ = AfterSuite(func() {
	if pool != nil {
		pool.Close()
	}
})

var _ = BeforeEach(func() {
	_, err := pool.Exec(context.Background(),
		"drop schema if exists "+schema+" cascade; create schema "+schema+";")
	Expect(err).NotTo(HaveOccurred())
	Expect(postgres.Migrate(context.Background(), pool)).To(Succeed())
})

// stack 是起在真实路由上的一份服务：库是真的，模型是假的。
type stack struct {
	url    string
	server *httptest.Server
}

// testDatabaseName 报告库名是否带测试标记：_test 后缀或 _fix 段（如 lunyu_fix_a）。
func testDatabaseName(name string) bool {
	if strings.HasSuffix(name, "_test") {
		return true
	}
	for _, part := range strings.Split(name, "_") {
		if part == "fix" {
			return true
		}
	}
	return false
}

// newStack 按给定的假模型开关装配一份服务；options 用来收紧流式超时。
func newStack(config fake.Config, options ...conversationapp.StreamConfig) *stack {
	generator := fake.New(config)
	cache, err := memory.NewCatalogCache(time.Minute, clock.System{})
	Expect(err).NotTo(HaveOccurred())

	conversationRepository := postgres.NewConversationRepository(pool)
	accountRepository := postgres.NewAccountRepository(pool)
	walletRepository := postgres.NewWalletRepository(pool)
	sages := postgres.NewConversationSageDirectory(pool)
	quotaRepository := postgres.NewGuestQuotaRepository(pool)

	billing := billingAdapter{
		affordable: walletapp.NewCheckAffordable(walletRepository),
		charge:     walletapp.NewChargeAnswer(walletRepository),
		balance:    walletapp.NewReadBalance(walletRepository),
	}
	ensureAccount := accountapp.NewEnsureAccount(accountRepository, clock.System{})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	streamConfig := conversationapp.StreamConfig{Logger: logger}
	if len(options) > 0 {
		streamConfig = options[0]
		if streamConfig.Logger == nil {
			streamConfig.Logger = logger
		}
	}

	handler := apihandler.NewServerWithAccounts(
		catalogapp.NewListSages(postgres.NewSageRepository(pool), cache),
		pool,
		apihandler.ConversationUseCases{
			Open:     conversationapp.NewOpenConversation(conversationRepository, sages, clock.System{}),
			Messages: conversationapp.NewListMessages(conversationRepository),
			Rounds: conversationapp.NewStartRound(
				conversationRepository, sages, accountRepository, billing,
				generator, generator, clock.System{},
				conversationapp.NewGuestRoundQuota(quotaRepository, clock.System{}),
				streamConfig,
			),
			Continue: conversationapp.NewContinueRound(
				conversationRepository, sages, billing, generator, clock.System{}, streamConfig,
			),
		},
		apihandler.AccountUseCases{
			Ensure:   ensureAccount,
			Complete: accountapp.NewCompleteProfile(accountRepository, clock.System{}),
			Claim:    accountapp.NewClaimGuest(accountRepository),
		},
		conversationapp.NewGuestRemaining(quotaRepository, clock.System{}),
		apihandler.CodeUseCases{
			Redeem: walletapp.NewRedeemCode(
				walletRepository, accountEnsurer{useCase: ensureAccount}, clock.System{},
			),
		},
		logger,
	).WithDevAuth(true).Handler()

	server := httptest.NewServer(handler)
	return &stack{url: server.URL, server: server}
}

// billingAdapter 把钱包上下文的用例接到会话上下文的端口上。
type billingAdapter struct {
	affordable *walletapp.CheckAffordable
	charge     *walletapp.ChargeAnswer
	balance    *walletapp.ReadBalance
}

func (b billingAdapter) CanAfford(ctx context.Context, accountRef string) (bool, error) {
	return b.affordable.Execute(ctx, accountRef)
}

func (b billingAdapter) ChargeAnswer(
	ctx context.Context, accountRef, roundID, messageID string, at time.Time,
) (bool, error) {
	result, err := b.charge.Execute(ctx, accountRef, roundID, messageID, at)
	if err != nil {
		return false, err
	}
	// 已计过费的应答按计费成功处理：流水已经在那里，本次不再扣。
	return result.Status != walletapp.ChargeInsufficient, nil
}

func (b billingAdapter) Balance(ctx context.Context, accountRef string) (int64, error) {
	return b.balance.Execute(ctx, accountRef)
}

// accountEnsurer 在兑换前先保证账号与初始额度落库。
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

// accountHeaders 是账号请求的凭证头。
func accountHeaders(accountRef string) map[string]string {
	return map[string]string{
		"Authorization": "Bearer dev:" + accountRef,
		"Content-Type":  "application/json",
	}
}

// guestHeaders 是游客请求的设备标识与网关注入的出口地址。
func guestHeaders(deviceID, exitIP string) map[string]string {
	return map[string]string{
		"X-Guest-Id":      deviceID,
		"X-Forwarded-For": exitIP,
		"Content-Type":    "application/json",
	}
}

// request 发一次请求，返回状态码与响应体。
func request(method, url string, body any, headers map[string]string) (int, []byte) {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		Expect(err).NotTo(HaveOccurred())
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, url, payload)
	Expect(err).NotTo(HaveOccurred())
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	response, err := http.DefaultClient.Do(req)
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	Expect(err).NotTo(HaveOccurred())
	return response.StatusCode, raw
}

// sseEvent 是事件流里的一帧。
type sseEvent struct {
	name string
	data map[string]any
}

// parseEvents 把事件流文本拆成帧。
func parseEvents(raw string) []sseEvent {
	events := make([]sseEvent, 0, 16)
	for _, block := range strings.Split(raw, "\n\n") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		event := sseEvent{data: map[string]any{}}
		for _, line := range strings.Split(block, "\n") {
			switch {
			case strings.HasPrefix(line, "event: "):
				event.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				Expect(json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event.data)).To(Succeed())
			}
		}
		events = append(events, event)
	}
	return events
}

// eventNames 只留帧名，用来比事件顺序。
func eventNames(events []sseEvent) []string {
	names := make([]string, 0, len(events))
	for _, event := range events {
		names = append(names, event.name)
	}
	return names
}

// expectOrder 断言两个事件名在流里的先后顺序。
func expectOrder(names []string, before, after string) {
	beforeIndex, afterIndex := -1, -1
	for index, name := range names {
		if name == before && beforeIndex < 0 {
			beforeIndex = index
		}
		if name == after && afterIndex < 0 {
			afterIndex = index
		}
	}
	ExpectWithOffset(1, beforeIndex).To(BeNumerically(">=", 0))
	ExpectWithOffset(1, afterIndex).To(BeNumerically(">", beforeIndex))
}

// firstEvent 取第一帧指定名字的载荷。
func firstEvent(events []sseEvent, name string) (map[string]any, bool) {
	for _, event := range events {
		if event.name == name {
			return event.data, true
		}
	}
	return nil, false
}

// errorCode 取错误响应里的错误码。
func errorCode(raw []byte) string {
	var body struct {
		Code string `json:"code"`
	}
	Expect(json.Unmarshal(raw, &body)).To(Succeed())
	return body.Code
}

// decodeInto 把响应体解到指定结构。
func decodeInto(raw []byte, target any) {
	Expect(json.Unmarshal(raw, target)).To(Succeed())
}

// scalarInt 查一个整数值。
func scalarInt(query string, args ...any) int {
	var value int
	Expect(pool.QueryRow(context.Background(), query, args...).Scan(&value)).To(Succeed())
	return value
}

// scalarInt64 查一个整数余额。
func scalarInt64(query string) int64 {
	var value int64
	Expect(pool.QueryRow(context.Background(), query).Scan(&value)).To(Succeed())
	return value
}

// scalarString 查一个字符串值。
func scalarString(query string, args ...any) string {
	var value string
	Expect(pool.QueryRow(context.Background(), query, args...).Scan(&value)).To(Succeed())
	return value
}

// scalarTime 查一个时间值。
func scalarTime(query string) *time.Time {
	var value *time.Time
	Expect(pool.QueryRow(context.Background(), query).Scan(&value)).To(Succeed())
	return value
}

// login 取回账号并补齐资料，让账号能开轮。
func login(s *stack, accountRef string) {
	status, _ := request(http.MethodGet, s.url+"/api/v1/me", nil, accountHeaders(accountRef))
	Expect(status).To(Equal(http.StatusOK))
	status, raw := request(http.MethodPost, s.url+"/api/v1/me/profile",
		map[string]string{"nick": "测试者", "avatarMark": "鱼"}, accountHeaders(accountRef))
	Expect(status).To(Equal(http.StatusOK))
	Expect(raw).NotTo(BeEmpty())
}

// openSingle 建一条私聊会话。
func openSingle(s *stack, accountRef string, sageID int) string {
	status, raw := request(http.MethodPost, s.url+"/api/v1/conversations",
		map[string]any{"kind": "single", "sageId": sageID}, accountHeaders(accountRef))
	Expect(status).To(Equal(http.StatusOK))
	var body struct {
		ConversationID string `json:"conversationId"`
	}
	decodeInto(raw, &body)
	Expect(body.ConversationID).NotTo(BeEmpty())
	return body.ConversationID
}

// openGroup 建一条群聊会话。
func openGroup(s *stack, accountRef string) string {
	status, raw := request(http.MethodPost, s.url+"/api/v1/conversations",
		map[string]any{"kind": "group"}, accountHeaders(accountRef))
	Expect(status).To(Equal(http.StatusOK))
	var body struct {
		ConversationID string `json:"conversationId"`
	}
	decodeInto(raw, &body)
	Expect(body.ConversationID).NotTo(BeEmpty())
	return body.ConversationID
}

// requestID 生成一个不重复的请求标识。
func requestID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}
