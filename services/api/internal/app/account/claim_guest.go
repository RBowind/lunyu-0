package account

import (
	"context"
	"strings"
)

// ClaimGuestInput 是一次登录后的游客会话认领。
type ClaimGuestInput struct {
	AccountRef string
	GuestID    string
}

// ClaimGuest 把登录前的游客设备名下会话改挂到账号。
type ClaimGuest struct {
	claimer GuestClaimer
}

// NewClaimGuest 装配游客会话认领的用例。
func NewClaimGuest(claimer GuestClaimer) *ClaimGuest {
	return &ClaimGuest{claimer: claimer}
}

// Execute 只改会话归属，不合并、不删除、不新建，也不动游客次数。
func (uc *ClaimGuest) Execute(ctx context.Context, input ClaimGuestInput) (int, error) {
	if input.AccountRef == "" {
		return 0, ErrInvalidAccountRef
	}
	guestID := strings.TrimSpace(input.GuestID)
	if guestID == "" {
		return 0, ErrInvalidGuestID
	}
	return uc.claimer.ClaimGuestConversations(ctx, guestID, input.AccountRef)
}
