package http

import (
	"sync"
	"time"
)

const (
	defaultRedeemPerAccount = 10
	defaultRedeemPerIP      = 30
	redeemWindow            = time.Minute
)

// RedeemLimiter 按账号与出口分别计数兑换次数，只在内存里保留当前窗口。
type RedeemLimiter struct {
	mu         sync.Mutex
	perAccount int
	perIP      int
	window     time.Duration
	now        func() time.Time
	accounts   map[string]redeemBucket
	ips        map[string]redeemBucket
}

type redeemBucket struct {
	start time.Time
	count int
}

// NewRedeemLimiter 按窗口与两侧上限建限流器；now 为空时用系统时钟。
func NewRedeemLimiter(perAccount, perIP int, window time.Duration, now func() time.Time) *RedeemLimiter {
	if now == nil {
		now = time.Now
	}
	return &RedeemLimiter{
		perAccount: perAccount,
		perIP:      perIP,
		window:     window,
		now:        now,
		accounts:   make(map[string]redeemBucket),
		ips:        make(map[string]redeemBucket),
	}
}

// Allow 在账号与出口都还有额度时各记一次，任一超限即拒绝且不计数。
func (l *RedeemLimiter) Allow(accountRef, ip string) bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	at := l.now()
	if !withinLimit(l.accounts[accountRef], l.perAccount, l.window, at) {
		return false
	}
	if !withinLimit(l.ips[ip], l.perIP, l.window, at) {
		return false
	}
	l.accounts[accountRef] = bumpBucket(l.accounts[accountRef], l.window, at)
	l.ips[ip] = bumpBucket(l.ips[ip], l.window, at)
	return true
}

func withinLimit(bucket redeemBucket, limit int, window time.Duration, at time.Time) bool {
	if at.Sub(bucket.start) >= window {
		return true
	}
	return bucket.count < limit
}

func bumpBucket(bucket redeemBucket, window time.Duration, at time.Time) redeemBucket {
	if at.Sub(bucket.start) >= window {
		return redeemBucket{start: at, count: 1}
	}
	bucket.count++
	return bucket
}
