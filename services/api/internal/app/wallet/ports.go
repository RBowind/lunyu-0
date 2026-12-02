// Package wallet 定义钱包上下文的应用用例与外部端口。
package wallet

import (
	"context"
	"time"

	"lunyu/internal/domain/code"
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

// RedeemResult 是一次兑换的结果：入账额度、入账后的余额与码种。
type RedeemResult struct {
	AmountFish  int64
	BalanceFish int64
	Kind        code.Kind
}

// CodeRepository 是补额码的存储端口：兑换记录、流水与余额只在它的一条事务里一起写。
type CodeRepository interface {
	// Redeem 校验码并在一条事务里写兑换记录、入账流水与余额；
	// 唯一约束冲突表示码已用过，作废或不存在的码按码无效返回。
	Redeem(ctx context.Context, accountID, normalizedCode string, at time.Time) (RedeemResult, error)
}

// AccountEnsurer 按账号标识取账号，没有则开户，返回账号标识。
type AccountEnsurer interface {
	Ensure(ctx context.Context, accountRef string) (accountID string, err error)
}

// Clock 返回业务时间的唯一来源。
type Clock interface {
	Now() time.Time
}
