package wallet

import (
	"context"
	"strings"

	"lunyu/internal/domain/code"
)

// RedeemCode 兑换邀请码或兑换码：规范化码面、取账号，再交给仓储在一条事务里入账。
type RedeemCode struct {
	repository CodeRepository
	accounts   AccountEnsurer
	clock      Clock
}

// NewRedeemCode 装配兑换补额码用例。
func NewRedeemCode(repository CodeRepository, accounts AccountEnsurer, clock Clock) *RedeemCode {
	return &RedeemCode{repository: repository, accounts: accounts, clock: clock}
}

// Execute 校验账号与码面后交给仓储；金额只按码面从码表取值。
func (uc *RedeemCode) Execute(ctx context.Context, accountRef, rawCode string) (RedeemResult, error) {
	trimmedAccount := strings.TrimSpace(accountRef)
	if trimmedAccount == "" {
		return RedeemResult{}, ErrInvalidAccountRef
	}
	normalized, err := code.Normalize(rawCode)
	if err != nil {
		return RedeemResult{}, err
	}
	accountID, err := uc.accounts.Ensure(ctx, trimmedAccount)
	if err != nil {
		return RedeemResult{}, err
	}
	return uc.repository.Redeem(ctx, accountID, normalized, uc.clock.Now())
}
