// Package account 提供登录取账号、写资料的用例与外部端口。
package account

import (
	"context"
	"errors"
	"time"

	"lunyu/internal/domain/account"
)

var (
	// ErrInvalidAccountRef 表示请求没有带上账号标识。
	ErrInvalidAccountRef = errors.New("invalid account ref")
	// ErrAccountNotFound 表示按标识没有取到账号。
	ErrAccountNotFound = errors.New("account not found")
	// ErrInvalidGuestID 表示请求没有带上游客设备标识。
	ErrInvalidGuestID = errors.New("invalid guest id")
)

// Clock 返回业务时间的唯一来源。
type Clock interface {
	Now() time.Time
}

// Repository 是账号上下文对存储的端口。
//
// Provision 在一条事务里建账号、钱包与初始额度流水；账号已存在时只读返回，
// 因此同一账号标识并发首次请求也只入账一次。余额的写入只发生在该事务内。
type Repository interface {
	Provision(ctx context.Context, accountRef string, now time.Time) (account.Account, int64, error)
	UpdateProfile(ctx context.Context, accountID, nick, avatarMark string, at time.Time) error
}

// GuestClaimer 把游客名下的会话在一条事务里改挂到账号，返回改挂条数。
// 已经属于账号的会话不在改动范围内，因此重复认领返回零。
type GuestClaimer interface {
	ClaimGuestConversations(ctx context.Context, guestKey, accountKey string) (int, error)
}
