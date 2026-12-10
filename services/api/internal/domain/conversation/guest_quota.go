package conversation

import "time"

const (
	// GuestFreeRounds 是游客免费轮数上限，设备与出口两侧共用。
	GuestFreeRounds = 3
	// GuestIPWindow 是出口计数的窗口长度，到期归零重计。
	GuestIPWindow = 30 * 24 * time.Hour
)

// GuestUsage 是开轮前读到的一对计数快照。
type GuestUsage struct {
	DeviceUsed    int
	IPUsed        int
	IPWindowStart time.Time
}

// DeviceRemaining 是设备侧剩余次数。
func (u GuestUsage) DeviceRemaining() int {
	return remainingRounds(GuestFreeRounds - u.DeviceUsed)
}

// IPWindowExpired 报告出口窗口是否已经到期；零值表示还没开始计数。
func (u GuestUsage) IPWindowExpired(now time.Time) bool {
	return !u.IPWindowStart.IsZero() && now.Sub(u.IPWindowStart) >= GuestIPWindow
}

// IPRemaining 是出口侧剩余次数；窗口到期按零次已用算。
func (u GuestUsage) IPRemaining(now time.Time) int {
	used := u.IPUsed
	if u.IPWindowExpired(now) {
		used = 0
	}
	return remainingRounds(GuestFreeRounds - used)
}

// Remaining 取两侧剩余较小值。
func (u GuestUsage) Remaining(now time.Time) int {
	return min(u.DeviceRemaining(), u.IPRemaining(now))
}

// Allowed 报告两侧是否都还有剩余。
func (u GuestUsage) Allowed(now time.Time) bool {
	return u.Remaining(now) > 0
}

// AfterRound 返回扣掉一轮之后的快照；出口窗口到期先归零再计。
func (u GuestUsage) AfterRound(now time.Time) GuestUsage {
	next := GuestUsage{DeviceUsed: min(u.DeviceUsed+1, GuestFreeRounds)}
	if u.IPWindowExpired(now) {
		next.IPUsed = 1
		next.IPWindowStart = now
		return next
	}
	next.IPUsed = min(u.IPUsed+1, GuestFreeRounds)
	next.IPWindowStart = u.IPWindowStart
	if next.IPWindowStart.IsZero() {
		next.IPWindowStart = now
	}
	return next
}

func remainingRounds(left int) int {
	if left < 0 {
		return 0
	}
	return left
}
