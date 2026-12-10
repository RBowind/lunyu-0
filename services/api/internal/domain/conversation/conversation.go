// Package conversation 持有会话、轮次与消息的领域规则，只依赖标准库。
package conversation

import "time"

// CouncilSeats 是群聊圆桌的固定席位数。
const CouncilSeats = 8

// MinSeats 是阵容允许的最少人数。
const MinSeats = CouncilSeats

// MaxSeats 是阵容允许的最多人数。
const MaxSeats = CouncilSeats

// Kind 是会话类型。
type Kind string

const (
	// KindSingle 是私聊会话。
	KindSingle Kind = "single"
	// KindGroup 是群聊会话。
	KindGroup Kind = "group"
)

// OwnerType 是会话语义的归属类型。
type OwnerType string

const (
	// OwnerAccount 表示会话归账号。
	OwnerAccount OwnerType = "account"
	// OwnerGuest 表示会话归游客设备。
	OwnerGuest OwnerType = "guest"
)

// Owner 是一次请求对应的归属方。
type Owner struct {
	Type OwnerType
	Key  string
}

// Conversation 是一段连续对话。
type Conversation struct {
	ID             string
	Kind           Kind
	OwnerType      OwnerType
	OwnerKey       string
	SageID         *int
	Seats          []int
	CreatedAt      time.Time
	LastActivityAt time.Time
}

// BelongsTo 报告会话是否属于该归属方。
func (c Conversation) BelongsTo(owner Owner) bool {
	return c.OwnerType == owner.Type && c.OwnerKey == owner.Key
}
