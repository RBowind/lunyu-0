package http

import (
	"context"
	"errors"
	"net/http"
	"net/netip"

	accountapp "lunyu/internal/app/account"
	conversationapp "lunyu/internal/app/conversation"
	"lunyu/internal/domain/account"
	"lunyu/internal/domain/conversation"
)

// GuestQuota 报告游客设备与出口两侧剩余次数的较小值。
type GuestQuota interface {
	Remaining(ctx context.Context, deviceID string, ip netip.Addr) (int, error)
}

type meResponse struct {
	Authed           bool   `json:"authed"`
	BalanceFish      *int64 `json:"balanceFish"`
	GuestRemaining   *int   `json:"guestRemaining"`
	ProfileCompleted bool   `json:"profileCompleted"`
}

type profileRequest struct {
	Nick       string `json:"nick"`
	AvatarMark string `json:"avatarMark"`
}

type profileResponse struct {
	ProfileCompleted bool `json:"profileCompleted"`
}

type claimGuestRequest struct {
	GuestID string `json:"guestId"`
}

type claimGuestResponse struct {
	Claimed int `json:"claimed"`
}

// currentUser 返回当前凭证下的登录状态、余额、游客剩余次数与资料是否填完。
func (s *Server) currentUser(w http.ResponseWriter, r *http.Request) {
	owner, err := s.ownerFromRequest(r)
	if err != nil {
		s.writeConversationError(w, r, err)
		return
	}

	if owner.Type == conversation.OwnerGuest {
		ip, err := clientIP(r)
		if err != nil {
			s.writeConversationError(w, r, conversationapp.ErrInvalidInput)
			return
		}
		remaining, err := s.guestQuota.Remaining(r.Context(), owner.Key, ip)
		if err != nil {
			s.writeAccountError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, meResponse{
			Authed: false, BalanceFish: nil, GuestRemaining: &remaining, ProfileCompleted: false,
		})
		return
	}

	result, err := s.accounts.Ensure.Execute(r.Context(), owner.Key)
	if err != nil {
		s.writeAccountError(w, r, err)
		return
	}
	balance := result.BalanceFish
	writeJSON(w, http.StatusOK, meResponse{
		Authed:           true,
		BalanceFish:      &balance,
		GuestRemaining:   nil,
		ProfileCompleted: result.Account.ProfileCompleted(),
	})
}

// saveProfile 写入昵称与头像标记，完成后资料浮层不再出现。
func (s *Server) saveProfile(w http.ResponseWriter, r *http.Request) {
	owner, err := s.ownerFromRequest(r)
	if err != nil {
		s.writeConversationError(w, r, err)
		return
	}
	if owner.Type != conversation.OwnerAccount {
		s.writeConversationError(w, r, errUnauthenticated)
		return
	}

	var body profileRequest
	if err := decodeJSON(w, r, &body); err != nil {
		s.writeAccountError(w, r, account.ErrAvatarMarkInvalid)
		return
	}
	if _, err := s.accounts.Complete.Execute(r.Context(), accountapp.CompleteProfileInput{
		AccountRef: owner.Key, Nick: body.Nick, AvatarMark: body.AvatarMark,
	}); err != nil {
		s.writeAccountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, profileResponse{ProfileCompleted: true})
}

// claimGuest 把登录前游客设备名下的会话改挂到当前账号，返回改挂条数。
func (s *Server) claimGuest(w http.ResponseWriter, r *http.Request) {
	owner, err := s.ownerFromRequest(r)
	if err != nil {
		s.writeConversationError(w, r, err)
		return
	}
	if owner.Type != conversation.OwnerAccount {
		s.writeConversationError(w, r, errUnauthenticated)
		return
	}

	var body claimGuestRequest
	if err := decodeJSON(w, r, &body); err != nil {
		s.writeAccountError(w, r, accountapp.ErrInvalidGuestID)
		return
	}
	claimed, err := s.accounts.Claim.Execute(r.Context(), accountapp.ClaimGuestInput{
		AccountRef: owner.Key, GuestID: body.GuestID,
	})
	if err != nil {
		s.writeAccountError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, claimGuestResponse{Claimed: claimed})
}

func (s *Server) writeAccountError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	body := errorResponse{Code: "INTERNAL_ERROR", Message: "服务暂时不可用，请稍后重试"}
	switch {
	case errors.Is(err, errUnauthenticated), errors.Is(err, accountapp.ErrInvalidAccountRef):
		status = http.StatusUnauthorized
		body = errorResponse{Code: "UNAUTHENTICATED", Message: "请先登录或带上游客标识"}
	case errors.Is(err, accountapp.ErrInvalidGuestID):
		status = http.StatusBadRequest
		body = errorResponse{Code: "INVALID_INPUT", Message: "请求缺少必要字段"}
	case errors.Is(err, account.ErrNickEmpty),
		errors.Is(err, account.ErrNickTooLong),
		errors.Is(err, account.ErrAvatarMarkInvalid):
		status = http.StatusBadRequest
		body = errorResponse{Code: "INVALID_PROFILE", Message: "昵称要填 1 到 12 字，并选一个标记"}
	default:
		s.logger.ErrorContext(r.Context(), "account request failed",
			"request_id", requestIDFrom(r.Context()),
			"error", err,
		)
	}
	writeJSON(w, status, body)
}
