package conversation

import (
	"context"
	"net/netip"

	"lunyu/internal/domain/conversation"
)

// GuestRoundQuota 在开轮前扣一次游客免费次数，与会话类型和阵容人数无关。
type GuestRoundQuota struct {
	quota GuestQuota
	clock Clock
}

// NewGuestRoundQuota 装配游客次数闸门。
func NewGuestRoundQuota(quota GuestQuota, clock Clock) *GuestRoundQuota {
	return &GuestRoundQuota{quota: quota, clock: clock}
}

// Consume 对游客会话扣一次次数；账号会话直接放行。
func (q *GuestRoundQuota) Consume(ctx context.Context, target conversation.Conversation, ip netip.Addr) error {
	if target.OwnerType != conversation.OwnerGuest {
		return nil
	}
	if target.OwnerKey == "" || !ip.IsValid() {
		return ErrInvalidInput
	}
	return q.quota.Consume(ctx, target.OwnerKey, ip, q.clock.Now())
}
