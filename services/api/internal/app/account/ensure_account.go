package account

import (
	"context"

	"lunyu/internal/domain/account"
)

// EnsureResult 是登录取账号的结果：账号行与当前余额。
type EnsureResult struct {
	Account     account.Account
	BalanceFish int64
}

// EnsureAccount 按账号标识取回账号；首次登录时开户并发放初始额度。
type EnsureAccount struct {
	repository Repository
	clock      Clock
}

// NewEnsureAccount 装配登录取账号的用例。
func NewEnsureAccount(repository Repository, clock Clock) *EnsureAccount {
	return &EnsureAccount{repository: repository, clock: clock}
}

// Execute 返回账号与余额，不存在则在一条事务里建好账号、钱包与初始额度流水。
func (uc *EnsureAccount) Execute(ctx context.Context, accountRef string) (EnsureResult, error) {
	if accountRef == "" {
		return EnsureResult{}, ErrInvalidAccountRef
	}
	item, balance, err := uc.repository.Provision(ctx, accountRef, uc.clock.Now())
	if err != nil {
		return EnsureResult{}, err
	}
	return EnsureResult{Account: item, BalanceFish: balance}, nil
}
