// Package account 定义账号与资料的领域规则，不依赖存储与协议。
package account

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxNickRunes 是昵称上限，按字数（Unicode 码点）计。
const MaxNickRunes = 12

// AvatarMarks 是资料浮层可选的六个单字标记。
var AvatarMarks = []string{"鱼", "墨", "问", "论", "席", "灯"}

var (
	// ErrNickEmpty 表示昵称去掉首尾空白后为空。
	ErrNickEmpty = errors.New("nick empty")
	// ErrNickTooLong 表示昵称超过 12 字。
	ErrNickTooLong = errors.New("nick too long")
	// ErrAvatarMarkInvalid 表示头像标记不在六个取值之内。
	ErrAvatarMarkInvalid = errors.New("avatar mark invalid")
)

// Account 是账号体系标识在本服务里的投影；余额不在这里保存。
type Account struct {
	ID                 string
	Ref                string
	Nick               *string
	AvatarMark         *string
	ProfileCompletedAt *time.Time
	CreatedAt          time.Time
}

// ProfileCompleted 报告昵称与头像标记是否都已补齐。
func (a Account) ProfileCompleted() bool {
	return a.ProfileCompletedAt != nil
}

// NormalizeNick 去掉首尾空白，空串表示没填。
func NormalizeNick(raw string) string {
	return strings.TrimSpace(raw)
}

// ValidateProfile 校验资料浮层提交的昵称与头像标记。
func ValidateProfile(nick, avatarMark string) error {
	trimmed := NormalizeNick(nick)
	if trimmed == "" {
		return ErrNickEmpty
	}
	if utf8.RuneCountInString(trimmed) > MaxNickRunes {
		return ErrNickTooLong
	}
	if !IsAvatarMark(avatarMark) {
		return ErrAvatarMarkInvalid
	}
	return nil
}

// IsAvatarMark 判定取值是否属于六个标记。
func IsAvatarMark(value string) bool {
	for _, mark := range AvatarMarks {
		if mark == value {
			return true
		}
	}
	return false
}
