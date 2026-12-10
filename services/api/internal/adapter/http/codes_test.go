package http_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	apihandler "lunyu/internal/adapter/http"
	walletapp "lunyu/internal/app/wallet"
	"lunyu/internal/domain/code"
)

var redeemTestNow = time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

type redeemClock struct{ now time.Time }

func (c redeemClock) Now() time.Time { return c.now }

type redeemCall struct {
	accountID string
	code      string
}

type fakeRedeemRepository struct {
	result walletapp.RedeemResult
	err    error
	calls  []redeemCall
}

func (f *fakeRedeemRepository) Redeem(
	_ context.Context,
	accountID, normalizedCode string,
	_ time.Time,
) (walletapp.RedeemResult, error) {
	f.calls = append(f.calls, redeemCall{accountID: accountID, code: normalizedCode})
	return f.result, f.err
}

type fakeAccountEnsurer struct {
	id   string
	err  error
	refs []string
}

func (f *fakeAccountEnsurer) Ensure(_ context.Context, accountRef string) (string, error) {
	f.refs = append(f.refs, accountRef)
	return f.id, f.err
}

func newCodeAPI(
	repository *fakeRedeemRepository,
	ensurer *fakeAccountEnsurer,
	limiter *apihandler.RedeemLimiter,
) *httptest.Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	redeem := walletapp.NewRedeemCode(repository, ensurer, redeemClock{now: redeemTestNow})
	codes := apihandler.CodeUseCases{Redeem: redeem, Limiter: limiter}
	handler := apihandler.NewServerWithAccounts(
		&fakeLister{}, &fakeReady{}, apihandler.ConversationUseCases{},
		apihandler.AccountUseCases{}, &fakeGuestQuota{remaining: 1}, codes, logger,
	).WithDevAuth(true).Handler()
	return httptest.NewServer(handler)
}

var _ = Describe("POST /api/v1/codes/redeem", func() {
	accountHeaders := map[string]string{
		"Authorization": "Bearer dev:web-ref", "Content-Type": "application/json",
	}

	It("兑换成功返回补额金额、当前余额与码种", func() {
		repository := &fakeRedeemRepository{
			result: walletapp.RedeemResult{AmountFish: 50_000, BalanceFish: 59_960, Kind: code.KindInvite},
		}
		ensurer := &fakeAccountEnsurer{id: "acc-1"}
		api := newCodeAPI(repository, ensurer, nil)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/codes/redeem", `{"code":" invite-1 "}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		var body struct {
			AmountFish  int64  `json:"amountFish"`
			BalanceFish int64  `json:"balanceFish"`
			Kind        string `json:"kind"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.AmountFish).To(Equal(int64(50_000)))
		Expect(body.BalanceFish).To(Equal(int64(59_960)))
		Expect(body.Kind).To(Equal("invite"))
		Expect(repository.calls).To(Equal([]redeemCall{{accountID: "acc-1", code: "INVITE-1"}}))
	})

	It("码不存在或已作废返回 404 CODE_INVALID", func() {
		api := newCodeAPI(
			&fakeRedeemRepository{err: walletapp.ErrCodeInvalid},
			&fakeAccountEnsurer{id: "acc-1"}, nil,
		)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/codes/redeem", `{"code":"NOPE"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusNotFound))
		Expect(errorCodeOf(response)).To(Equal("CODE_INVALID"))
	})

	It("码已用过返回 409 CODE_USED", func() {
		api := newCodeAPI(
			&fakeRedeemRepository{err: walletapp.ErrCodeUsed},
			&fakeAccountEnsurer{id: "acc-1"}, nil,
		)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/codes/redeem", `{"code":"USED-1"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusConflict))
		Expect(errorCodeOf(response)).To(Equal("CODE_USED"))
	})

	It("格式非法的码按码无效返回且不进入兑换", func() {
		repository := &fakeRedeemRepository{}
		api := newCodeAPI(repository, &fakeAccountEnsurer{id: "acc-1"}, nil)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/codes/redeem", `{"code":"   "}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusNotFound))
		Expect(errorCodeOf(response)).To(Equal("CODE_INVALID"))
		Expect(repository.calls).To(BeEmpty())
	})

	It("游客凭证返回 401，不进入兑换", func() {
		repository := &fakeRedeemRepository{}
		api := newCodeAPI(repository, &fakeAccountEnsurer{id: "acc-1"}, nil)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/codes/redeem", `{"code":"INVITE-1"}`,
			map[string]string{"X-Guest-Id": "guest-1", "Content-Type": "application/json"})
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusUnauthorized))
		Expect(errorCodeOf(response)).To(Equal("UNAUTHENTICATED"))
		Expect(repository.calls).To(BeEmpty())
	})

	It("同一账号连续兑换超过限额返回 429 RATE_LIMITED", func() {
		limiter := apihandler.NewRedeemLimiter(1, 100, time.Minute, redeemClock{now: redeemTestNow}.Now)
		repository := &fakeRedeemRepository{
			result: walletapp.RedeemResult{AmountFish: 10_000, BalanceFish: 20_000, Kind: code.KindRedeem},
		}
		api := newCodeAPI(repository, &fakeAccountEnsurer{id: "acc-1"}, limiter)
		defer api.Close()

		first, err := postJSON(api.URL+"/api/v1/codes/redeem", `{"code":"R-1"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = first.Body.Close() }()
		Expect(first.StatusCode).To(Equal(http.StatusOK))

		second, err := postJSON(api.URL+"/api/v1/codes/redeem", `{"code":"R-2"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = second.Body.Close() }()
		Expect(second.StatusCode).To(Equal(http.StatusTooManyRequests))
		Expect(errorCodeOf(second)).To(Equal("RATE_LIMITED"))
		Expect(repository.calls).To(HaveLen(1))
	})
})

var _ = Describe("RedeemLimiter", func() {
	It("窗口过去后重新计数", func() {
		now := redeemTestNow
		limiter := apihandler.NewRedeemLimiter(1, 10, time.Minute, func() time.Time { return now })

		Expect(limiter.Allow("acc-1", "10.0.0.1")).To(BeTrue())
		Expect(limiter.Allow("acc-1", "10.0.0.1")).To(BeFalse())

		now = now.Add(time.Minute)
		Expect(limiter.Allow("acc-1", "10.0.0.1")).To(BeTrue())
	})

	It("出口超过限额时挡下不同账号", func() {
		limiter := apihandler.NewRedeemLimiter(10, 1, time.Minute, redeemClock{now: redeemTestNow}.Now)

		Expect(limiter.Allow("acc-1", "10.0.0.1")).To(BeTrue())
		Expect(limiter.Allow("acc-2", "10.0.0.1")).To(BeFalse())
		Expect(limiter.Allow("acc-2", "10.0.0.2")).To(BeTrue())
	})
})
