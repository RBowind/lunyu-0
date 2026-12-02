// Package wallet 定义鱼元流水与余额的领域规则。
package wallet

// InitialGrantFish 是账号首次创建时发放的初始额度。
const InitialGrantFish = 10_000

// Kind 是流水种类。
type Kind string

// 流水种类：初始额度、邀请码、兑换码、应答计费。
const (
	KindGrantInitial Kind = "grant_initial"
	KindInvite       Kind = "invite"
	KindRedeem       Kind = "redeem"
	KindCharge       Kind = "charge"
)

// RefType 是流水挂靠的对象类型。
type RefType string

// 挂靠对象：轮次、码、账号。
const (
	RefRound   RefType = "round"
	RefCode    RefType = "code"
	RefAccount RefType = "account"
)

// Entry 是一条流水，金额带符号，支出为负。
type Entry struct {
	ID             string
	AccountID      string
	Kind           Kind
	AmountFish     int
	RefType        RefType
	RefID          string
	IdempotencyKey string
}

// Wallet 是账号当前余额，等于其流水合计。
type Wallet struct {
	AccountID   string
	BalanceFish int64
}

// InitialGrantKey 是初始额度的计费键：账号标识加来源标识，同一账号只入账一次。
func InitialGrantKey(accountID string) string {
	return accountID + "|grant_initial"
}
