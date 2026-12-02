package account_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accountapp "lunyu/internal/app/account"
	"lunyu/internal/domain/account"
)

func TestAccountApp(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "账号用例")
}

var testNow = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

type fakeRepository struct {
	provisionCalls int
	updateCalls    int
	lastRef        string
	lastAccountID  string
	lastNick       string
	lastMark       string
	lastAt         time.Time
	err            error
	item           account.Account
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		item: account.Account{ID: "acc-1", Ref: "ref-1", CreatedAt: testNow},
	}
}

func (f *fakeRepository) Provision(_ context.Context, accountRef string, now time.Time) (account.Account, int64, error) {
	f.provisionCalls++
	f.lastRef = accountRef
	if f.err != nil {
		return account.Account{}, 0, f.err
	}
	item := f.item
	item.Ref = accountRef
	f.item = item
	return item, 10_000, nil
}

func (f *fakeRepository) UpdateProfile(_ context.Context, accountID, nick, avatarMark string, at time.Time) error {
	f.updateCalls++
	f.lastAccountID = accountID
	f.lastNick = nick
	f.lastMark = avatarMark
	f.lastAt = at
	if f.err != nil {
		return f.err
	}
	f.item.Nick = &nick
	f.item.AvatarMark = &avatarMark
	f.item.ProfileCompletedAt = &at
	return nil
}

type fakeClock struct{ now time.Time }

func (f fakeClock) Now() time.Time { return f.now }

func ensureAccount(repository accountapp.Repository) *accountapp.EnsureAccount {
	return accountapp.NewEnsureAccount(repository, fakeClock{now: testNow})
}

func completeProfile(repository accountapp.Repository) *accountapp.CompleteProfile {
	return accountapp.NewCompleteProfile(repository, fakeClock{now: testNow})
}

func mustNotHappen() string { return fmt.Sprintf("不应发生：%d", time.Now().UnixNano()) }
