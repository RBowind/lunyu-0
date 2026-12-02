package account

import (
	"context"

	"lunyu/internal/domain/account"
)

// CompleteProfileInput 是资料浮层的一次提交。
type CompleteProfileInput struct {
	AccountRef string
	Nick       string
	AvatarMark string
}

// CompleteProfile 校验并写入昵称与头像标记，写 profile_completed_at。
type CompleteProfile struct {
	repository Repository
	clock      Clock
}

// NewCompleteProfile 装配写资料的用例。
func NewCompleteProfile(repository Repository, clock Clock) *CompleteProfile {
	return &CompleteProfile{repository: repository, clock: clock}
}

// Execute 先校验再落库；账号不存在时先开户，不发放第二次初始额度。
func (uc *CompleteProfile) Execute(ctx context.Context, input CompleteProfileInput) (account.Account, error) {
	if input.AccountRef == "" {
		return account.Account{}, ErrInvalidAccountRef
	}
	nick := account.NormalizeNick(input.Nick)
	if err := account.ValidateProfile(nick, input.AvatarMark); err != nil {
		return account.Account{}, err
	}
	now := uc.clock.Now()
	item, _, err := uc.repository.Provision(ctx, input.AccountRef, now)
	if err != nil {
		return account.Account{}, err
	}
	if err := uc.repository.UpdateProfile(ctx, item.ID, nick, input.AvatarMark, now); err != nil {
		return account.Account{}, err
	}
	item.Nick = &nick
	mark := input.AvatarMark
	item.AvatarMark = &mark
	item.ProfileCompletedAt = &now
	return item, nil
}
