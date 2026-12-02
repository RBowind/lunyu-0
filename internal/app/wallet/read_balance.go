package wallet

import (
	"context"
	"strings"
)

// ReadBalance 读账号当前余额。
type ReadBalance struct {
	repository Repository
}

// NewReadBalance 装配读余额用例。
func NewReadBalance(repository Repository) *ReadBalance {
	return &ReadBalance{repository: repository}
}

// Execute 校验账号标识后读出余额。
func (uc *ReadBalance) Execute(ctx context.Context, accountRef string) (int64, error) {
	if strings.TrimSpace(accountRef) == "" {
		return 0, ErrInvalidAccountRef
	}
	return uc.repository.Balance(ctx, accountRef)
}
