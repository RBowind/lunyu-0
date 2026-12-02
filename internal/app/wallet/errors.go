package wallet

import "errors"

var (
	// ErrInvalidAccountRef 表示账号标识缺失，读不到余额。
	ErrInvalidAccountRef = errors.New("invalid account ref")
	// ErrInvalidCharge 表示计费缺少账号、轮或应答标识。
	ErrInvalidCharge = errors.New("invalid charge")
)
