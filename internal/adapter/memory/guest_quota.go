package memory

import (
	"context"
	"hash/fnv"
)

// StubGuestQuota 是议题 08 落地前的占位实现：按设备标识散列出一个 0–3 的值。
// 它不是产品规则，08 接入真实计数（设备与出口地址取小）后整个文件删除。
type StubGuestQuota struct{}

// NewStubGuestQuota 装配占位实现。
func NewStubGuestQuota() *StubGuestQuota {
	return &StubGuestQuota{}
}

// Remaining 返回占位剩余次数，同一设备标识每次得到同一个值。
func (StubGuestQuota) Remaining(_ context.Context, guestID string) (int, error) {
	if guestID == "" {
		return 0, nil
	}
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(guestID))
	return int(hasher.Sum32() % 4), nil
}
