package wallet

import (
	"context"
	"strings"
	"time"
)

// ChargeAnswer 在一条应答的首字到达时计一条。
type ChargeAnswer struct {
	repository Repository
}

// NewChargeAnswer 装配首字计费用例。
func NewChargeAnswer(repository Repository) *ChargeAnswer {
	return &ChargeAnswer{repository: repository}
}

// Execute 校验三个标识后交给仓储扣减；重复请求由计费键去重。
func (uc *ChargeAnswer) Execute(
	ctx context.Context,
	accountRef, roundID, messageID string,
	at time.Time,
) (ChargeResult, error) {
	if strings.TrimSpace(accountRef) == "" || strings.TrimSpace(roundID) == "" || strings.TrimSpace(messageID) == "" {
		return ChargeResult{}, ErrInvalidCharge
	}
	return uc.repository.Charge(ctx, accountRef, roundID, messageID, at)
}
