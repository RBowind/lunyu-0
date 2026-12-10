// Package code 定义邀请码与兑换码的领域规则：码面归一与额度。
package code

import (
	"errors"
	"strings"
)

// ErrInvalidCode 表示码面为空、超长或含不允许的字符。
var ErrInvalidCode = errors.New("invalid code")

// MaxLength 是码面允许的最大长度。
const MaxLength = 64

// Kind 是码种。
type Kind string

// 码种：邀请码按账号防重，兑换码单码全局一次。
const (
	KindInvite Kind = "invite"
	KindRedeem Kind = "redeem"
)

// InviteAmountFish 是邀请码的额度。
const InviteAmountFish = 50_000

// RedeemAmountFish 是兑换码的额度。
const RedeemAmountFish = 10_000

// StatusActive 表示码可兑换；其余状态按作废处理。
const StatusActive = "active"

// Normalize 去空白并转大写；只接受可打印 ASCII，码面不含空格。
func Normalize(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	normalized := strings.ToUpper(trimmed)
	if normalized == "" || len(normalized) > MaxLength {
		return "", ErrInvalidCode
	}
	for index := 0; index < len(normalized); index++ {
		char := normalized[index]
		if char < 0x21 || char > 0x7e {
			return "", ErrInvalidCode
		}
	}
	return normalized, nil
}

// Amount 返回码种对应的额度，未知码种为零。
func Amount(kind Kind) int {
	switch kind {
	case KindInvite:
		return InviteAmountFish
	case KindRedeem:
		return RedeemAmountFish
	default:
		return 0
	}
}
