package account_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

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

var _ = Describe("认领游客会话", func() {
	It("按游客标识与账号标识改挂，返回改挂条数", func(ctx SpecContext) {
		claimer := &fakeGuestClaimer{claimed: 2}

		claimed, err := accountapp.NewClaimGuest(claimer).Execute(ctx, accountapp.ClaimGuestInput{
			AccountRef: "web-ref", GuestID: " guest-1 ",
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(claimed).To(Equal(2))
		Expect(claimer.calls).To(Equal(1))
		Expect(claimer.guestKey).To(Equal("guest-1"))
		Expect(claimer.accountKey).To(Equal("web-ref"))
	})

	It("没有可改挂的会话时返回零", func(ctx SpecContext) {
		claimer := &fakeGuestClaimer{claimed: 0}

		claimed, err := accountapp.NewClaimGuest(claimer).Execute(ctx, accountapp.ClaimGuestInput{
			AccountRef: "web-ref", GuestID: "guest-1",
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(claimed).To(BeZero())
	})

	It("游客标识为空时不受理也不改挂", func(ctx SpecContext) {
		claimer := &fakeGuestClaimer{claimed: 1}

		_, err := accountapp.NewClaimGuest(claimer).Execute(ctx, accountapp.ClaimGuestInput{
			AccountRef: "web-ref", GuestID: "   ",
		})

		Expect(errors.Is(err, accountapp.ErrInvalidGuestID)).To(BeTrue())
		Expect(claimer.calls).To(BeZero())
	})

	It("没有账号标识时不受理", func(ctx SpecContext) {
		claimer := &fakeGuestClaimer{claimed: 1}

		_, err := accountapp.NewClaimGuest(claimer).Execute(ctx, accountapp.ClaimGuestInput{
			AccountRef: "", GuestID: "guest-1",
		})

		Expect(errors.Is(err, accountapp.ErrInvalidAccountRef)).To(BeTrue())
		Expect(claimer.calls).To(BeZero())
	})

	It("仓储出错时原样上报", func(ctx SpecContext) {
		claimer := &fakeGuestClaimer{err: errors.New("db down")}

		_, err := accountapp.NewClaimGuest(claimer).Execute(ctx, accountapp.ClaimGuestInput{
			AccountRef: "web-ref", GuestID: "guest-1",
		})

		Expect(err).To(MatchError("db down"))
	})
})
