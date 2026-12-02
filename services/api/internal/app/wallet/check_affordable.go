package wallet

import (
	"context"
	"strings"

	"lunyu/internal/domain/wallet"
)

// CheckAffordable 判定账号余额够不够一条应答。
type CheckAffordable struct {
	repository Repository
}

// NewCheckAffordable 装配余额闸门用例。
func NewCheckAffordable(repository Repository) *CheckAffordable {
	return &CheckAffordable{repository: repository}
}

// Execute 校验账号标识后判断余额，一条应答的价目由领域规则给出。
func (uc *CheckAffordable) Execute(ctx context.Context, accountRef string) (bool, error) {
	if strings.TrimSpace(accountRef) == "" {
		return false, ErrInvalidAccountRef
	}
	balance, err := uc.repository.Balance(ctx, accountRef)
	if err != nil {
		return false, err
	}
	return wallet.CanAfford(balance), nil
}
