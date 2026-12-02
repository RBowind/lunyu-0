// Package wallet 定义钱包上下文的应用用例与外部端口。
package wallet

import (
	"context"
	"time"
)

// ChargeStatus 说明一次首字计费的结果。
type ChargeStatus string

const (
	// ChargeApplied 表示本次写入了扣费流水并扣减了余额。
	ChargeApplied ChargeStatus = "applied"
	// ChargeRepeated 表示该应答已经计过费，本次不重复扣。
	ChargeRepeated ChargeStatus = "repeated"
	// ChargeInsufficient 表示余额不足一条，流水未写、余额未动。
	ChargeInsufficient ChargeStatus = "insufficient"
)

// ChargeResult 是一次首字计费的结果，余额是扣减之后（或余额不足时当时）的值。
type ChargeResult struct {
	Status      ChargeStatus
	BalanceFish int64
}

// Repository 是钱包上下文的存储端口；账本与余额只由它的实现写，且在同一条事务里。
type Repository interface {
	// Balance 返回账号当前余额；没有余额行的账号按零处理。
	Balance(ctx context.Context, accountRef string) (int64, error)
	// Charge 为一条应答写扣费流水并条件扣减余额；余额不足时不写流水，也不把余额扣成负数。
	Charge(ctx context.Context, accountRef, roundID, messageID string, at time.Time) (ChargeResult, error)
}
