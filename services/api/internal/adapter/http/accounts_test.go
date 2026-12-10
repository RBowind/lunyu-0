package http_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	apihandler "lunyu/internal/adapter/http"
	accountapp "lunyu/internal/app/account"
	"lunyu/internal/domain/account"
)

type fakeAccountRepository struct {
	provisionCalls int
	item           account.Account
	balance        int64
	updateCalls    int
	updatedNick    string
	updatedMark    string
}

func (f *fakeAccountRepository) Provision(_ context.Context, accountRef string, now time.Time) (account.Account, int64, error) {
	f.provisionCalls++
	item := f.item
	if item.ID == "" {
		item = account.Account{ID: "acc-1", CreatedAt: now}
	}
	item.Ref = accountRef
	f.item = item
	return item, f.balance, nil
}

func (f *fakeAccountRepository) UpdateProfile(_ context.Context, _ string, nick, avatarMark string, at time.Time) error {
	f.updateCalls++
	f.updatedNick = nick
	f.updatedMark = avatarMark
	f.item.Nick = &nick
	f.item.AvatarMark = &avatarMark
	f.item.ProfileCompletedAt = &at
	return nil
}

type guestQuotaCall struct {
	deviceID string
	ip       netip.Addr
}

type fakeGuestQuota struct {
	remaining int
	calls     []guestQuotaCall
}

func (f *fakeGuestQuota) Remaining(_ context.Context, deviceID string, ip netip.Addr) (int, error) {
	f.calls = append(f.calls, guestQuotaCall{deviceID: deviceID, ip: ip})
	return f.remaining, nil
}

func newAccountAPI(repository *fakeAccountRepository, quota apihandler.GuestQuota) *httptest.Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	accounts := apihandler.AccountUseCases{
		Ensure:   accountapp.NewEnsureAccount(repository, fixedClock{}),
		Complete: accountapp.NewCompleteProfile(repository, fixedClock{}),
	}
	handler := apihandler.NewServerWithAccounts(
		&fakeLister{}, &fakeReady{}, apihandler.ConversationUseCases{}, accounts, quota, apihandler.CodeUseCases{}, logger,
	).WithDevAuth(true).Handler()
	return httptest.NewServer(handler)
}

func newFakeAccountRepository() *fakeAccountRepository {
	return &fakeAccountRepository{balance: 10_000}
}

func getWithHeaders(url string, headers map[string]string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	return http.DefaultClient.Do(request)
}

func errorCodeOf(response *http.Response) string {
	var body struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(response.Body).Decode(&body)
	return body.Code
}

var _ = Describe("GET /api/v1/me", func() {
	accountHeaders := map[string]string{"Authorization": "Bearer dev:acc-ref"}

	It("未开启 dev auth 时拒绝 dev 凭证", func() {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		accounts := apihandler.AccountUseCases{
			Ensure: accountapp.NewEnsureAccount(newFakeAccountRepository(), fixedClock{}),
		}
		handler := apihandler.NewServerWithAccounts(
			&fakeLister{}, &fakeReady{}, apihandler.ConversationUseCases{}, accounts,
			&fakeGuestQuota{remaining: 2}, apihandler.CodeUseCases{}, logger,
		).Handler()
		api := httptest.NewServer(handler)
		defer api.Close()

		response, err := getWithHeaders(api.URL+"/api/v1/me", accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusUnauthorized))
	})

	It("登录账号首次请求取到余额与未完成的资料", func() {
		repository := newFakeAccountRepository()
		api := newAccountAPI(repository, &fakeGuestQuota{remaining: 2})
		defer api.Close()

		response, err := getWithHeaders(api.URL+"/api/v1/me", accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusOK))

		var body struct {
			Authed           bool   `json:"authed"`
			BalanceFish      *int64 `json:"balanceFish"`
			GuestRemaining   *int   `json:"guestRemaining"`
			ProfileCompleted bool   `json:"profileCompleted"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Authed).To(BeTrue())
		Expect(body.BalanceFish).NotTo(BeNil())
		Expect(*body.BalanceFish).To(Equal(int64(10_000)))
		Expect(body.GuestRemaining).To(BeNil())
		Expect(body.ProfileCompleted).To(BeFalse())
		Expect(repository.provisionCalls).To(Equal(1))
	})

	It("资料填完后返回 profileCompleted 为真", func() {
		repository := newFakeAccountRepository()
		completedAt := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
		repository.item = account.Account{
			ID: "acc-1", Ref: "acc-ref", ProfileCompletedAt: &completedAt, CreatedAt: completedAt,
		}
		api := newAccountAPI(repository, &fakeGuestQuota{remaining: 2})
		defer api.Close()

		response, err := getWithHeaders(api.URL+"/api/v1/me", accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		var body struct {
			ProfileCompleted bool `json:"profileCompleted"`
			Authed           bool `json:"authed"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Authed).To(BeTrue())
		Expect(body.ProfileCompleted).To(BeTrue())
	})

	It("游客返回剩余次数，余额为 null", func() {
		repository := newFakeAccountRepository()
		quota := &fakeGuestQuota{remaining: 1}
		api := newAccountAPI(repository, quota)
		defer api.Close()

		response, err := getWithHeaders(api.URL+"/api/v1/me", map[string]string{"X-Guest-Id": "device-1"})
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusOK))

		var body struct {
			Authed         bool   `json:"authed"`
			BalanceFish    *int64 `json:"balanceFish"`
			GuestRemaining *int   `json:"guestRemaining"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Authed).To(BeFalse())
		Expect(body.BalanceFish).To(BeNil())
		Expect(body.GuestRemaining).NotTo(BeNil())
		Expect(*body.GuestRemaining).To(Equal(1))
		Expect(repository.provisionCalls).To(BeZero())
		Expect(quota.calls).To(HaveLen(1))
		Expect(quota.calls[0].deviceID).To(Equal("device-1"))
		Expect(quota.calls[0].ip.IsValid()).To(BeTrue())
	})

	It("没有凭证也没有游客标识时返回 401", func() {
		api := newAccountAPI(newFakeAccountRepository(), &fakeGuestQuota{remaining: 1})
		defer api.Close()

		response, err := getWithHeaders(api.URL+"/api/v1/me", nil)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusUnauthorized))
	})
})

var _ = Describe("POST /api/v1/me/profile", func() {
	accountHeaders := map[string]string{
		"Authorization": "Bearer dev:acc-ref", "Content-Type": "application/json",
	}

	It("合法资料写库并返回完成", func() {
		repository := newFakeAccountRepository()
		api := newAccountAPI(repository, &fakeGuestQuota{remaining: 1})
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/me/profile",
			"{\"nick\":\"  阿鱼 \",\"avatarMark\":\"灯\"}", accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusOK))

		var body struct {
			ProfileCompleted bool `json:"profileCompleted"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.ProfileCompleted).To(BeTrue())
		Expect(repository.updateCalls).To(Equal(1))
		Expect(repository.updatedNick).To(Equal("阿鱼"))
		Expect(repository.updatedMark).To(Equal("灯"))
	})

	It("昵称为空返回 400 INVALID_PROFILE 且不落库", func() {
		repository := newFakeAccountRepository()
		api := newAccountAPI(repository, &fakeGuestQuota{remaining: 1})
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/me/profile",
			"{\"nick\":\"   \",\"avatarMark\":\"鱼\"}", accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusBadRequest))
		Expect(errorCodeOf(response)).To(Equal("INVALID_PROFILE"))
		Expect(repository.updateCalls).To(BeZero())
	})

	It("昵称超过十二字返回 400", func() {
		repository := newFakeAccountRepository()
		api := newAccountAPI(repository, &fakeGuestQuota{remaining: 1})
		defer api.Close()

		nicked := strings.Repeat("字", 13)
		response, err := postJSON(api.URL+"/api/v1/me/profile",
			"{\"nick\":\""+nicked+"\",\"avatarMark\":\"鱼\"}", accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusBadRequest))
		Expect(errorCodeOf(response)).To(Equal("INVALID_PROFILE"))
	})

	It("标记不在六值之内返回 400", func() {
		repository := newFakeAccountRepository()
		api := newAccountAPI(repository, &fakeGuestQuota{remaining: 1})
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/me/profile",
			"{\"nick\":\"阿鱼\",\"avatarMark\":\"星\"}", accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusBadRequest))
	})

	It("游客不能写资料", func() {
		repository := newFakeAccountRepository()
		api := newAccountAPI(repository, &fakeGuestQuota{remaining: 1})
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/me/profile",
			"{\"nick\":\"阿鱼\",\"avatarMark\":\"鱼\"}",
			map[string]string{"X-Guest-Id": "device-1", "Content-Type": "application/json"})
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusUnauthorized))
		Expect(repository.updateCalls).To(BeZero())
	})
})
