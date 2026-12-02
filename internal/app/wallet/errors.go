package wallet

import "errors"

var (
	// ErrInvalidAccountRef 表示账号标识缺失，读不到余额。
	ErrInvalidAccountRef = errors.New("invalid account ref")
	// ErrInvalidCharge 表示计费缺少账号、轮或应答标识。
	ErrInvalidCharge = errors.New("invalid charge")
	// ErrCodeInvalid 表示码不存在或已作废。
	ErrCodeInvalid = errors.New("code invalid")
	// ErrCodeUsed 表示邀请码对该账号已用，或兑换码全局已用。
	ErrCodeUsed = errors.New("code used")
	// ErrWalletMissing 表示账号没有钱包行，余额不可读。
	ErrWalletMissing = errors.New("wallet missing")
)
