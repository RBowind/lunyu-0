package http_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	apihandler "lunyu/internal/adapter/http"
	accountapp "lunyu/internal/app/account"
)

type fakeGuestClaimer struct {
	calls      int
	guestKey   string
	accountKey string
	claimed    int
	err        error
}

func (f *fakeGuestClaimer) ClaimGuestConversations(_ context.Context, guestKey, accountKey string) (int, error) {
	f.calls++
	f.guestKey = guestKey
	f.accountKey = accountKey
	if f.err != nil {
		return 0, f.err
	}
	return f.claimed, nil
}

func newClaimAPI(claimer *fakeGuestClaimer) *httptest.Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	accounts := apihandler.AccountUseCases{Claim: accountapp.NewClaimGuest(claimer)}
	handler := apihandler.NewServerWithAccounts(
		&fakeLister{}, &fakeReady{}, apihandler.ConversationUseCases{}, accounts,
		&fakeGuestQuota{remaining: 1}, apihandler.CodeUseCases{}, logger,
	).WithDevAuth(true).Handler()
	return httptest.NewServer(handler)
}

var _ = Describe("POST /api/v1/me/claim-guest", func() {
	accountHeaders := map[string]string{
		"Authorization": "Bearer dev:web-ref", "Content-Type": "application/json",
	}

	It("账号认领游客会话并返回改挂条数", func() {
		claimer := &fakeGuestClaimer{claimed: 2}
		api := newClaimAPI(claimer)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/me/claim-guest",
			`{"guestId":"guest-1"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusOK))

		var body struct {
			Claimed int `json:"claimed"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Claimed).To(Equal(2))
		Expect(claimer.calls).To(Equal(1))
		Expect(claimer.guestKey).To(Equal("guest-1"))
		Expect(claimer.accountKey).To(Equal("web-ref"))
	})

	It("重复认领返回零", func() {
		claimer := &fakeGuestClaimer{claimed: 0}
		api := newClaimAPI(claimer)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/me/claim-guest",
			`{"guestId":"guest-1"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusOK))

		var body struct {
			Claimed int `json:"claimed"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Claimed).To(BeZero())
	})

	It("没有凭证时返回 401 且不改挂", func() {
		claimer := &fakeGuestClaimer{claimed: 1}
		api := newClaimAPI(claimer)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/me/claim-guest",
			`{"guestId":"guest-1"}`, map[string]string{"Content-Type": "application/json"})
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusUnauthorized))
		Expect(errorCodeOf(response)).To(Equal("UNAUTHENTICATED"))
		Expect(claimer.calls).To(BeZero())
	})

	It("只带游客标识时返回 401", func() {
		claimer := &fakeGuestClaimer{claimed: 1}
		api := newClaimAPI(claimer)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/me/claim-guest",
			`{"guestId":"guest-1"}`,
			map[string]string{"X-Guest-Id": "guest-1", "Content-Type": "application/json"})
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusUnauthorized))
		Expect(claimer.calls).To(BeZero())
	})

	It("游客标识为空时返回 400 且不改挂", func() {
		claimer := &fakeGuestClaimer{claimed: 1}
		api := newClaimAPI(claimer)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/me/claim-guest",
			`{"guestId":"  "}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusBadRequest))
		Expect(errorCodeOf(response)).To(Equal("INVALID_INPUT"))
		Expect(claimer.calls).To(BeZero())
	})

	It("请求体不是合法 JSON 时返回 400", func() {
		claimer := &fakeGuestClaimer{claimed: 1}
		api := newClaimAPI(claimer)
		defer api.Close()

		response, err := postJSON(api.URL+"/api/v1/me/claim-guest", "{", accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		Expect(response.StatusCode).To(Equal(http.StatusBadRequest))
		Expect(claimer.calls).To(BeZero())
	})
})
