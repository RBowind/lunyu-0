package http

import (
	"errors"
	"net/http"

	walletapp "lunyu/internal/app/wallet"
	"lunyu/internal/domain/code"
	"lunyu/internal/domain/conversation"
)

type redeemRequest struct {
	Code string `json:"code"`
}

type redeemResponse struct {
	AmountFish  int64  `json:"amountFish"`
	BalanceFish int64  `json:"balanceFish"`
	Kind        string `json:"kind"`
}

// redeemCode 用补额码给当前账号加鱼元；账本与余额由用例在同一事务里写。
func (s *Server) redeemCode(w http.ResponseWriter, r *http.Request) {
	owner, err := s.ownerFromRequest(r)
	if err != nil {
		s.writeConversationError(w, r, err)
		return
	}
	if owner.Type != conversation.OwnerAccount {
		s.writeConversationError(w, r, errUnauthenticated)
		return
	}

	ipKey := ""
	if ip, err := clientIP(r); err == nil {
		ipKey = ip.String()
	}
	if !s.redeemLimiter.Allow(owner.Key, ipKey) {
		writeJSON(w, http.StatusTooManyRequests,
			errorResponse{Code: "RATE_LIMITED", Message: "试得太频繁了，稍等一会儿再试"})
		return
	}

	var body redeemRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest,
			errorResponse{Code: "INVALID_INPUT", Message: "请求缺少必要字段"})
		return
	}

	result, err := s.codes.Redeem.Execute(r.Context(), owner.Key, body.Code)
	if err != nil {
		s.writeRedeemError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, redeemResponse{
		AmountFish:  result.AmountFish,
		BalanceFish: result.BalanceFish,
		Kind:        string(result.Kind),
	})
}

func (s *Server) writeRedeemError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	body := errorResponse{Code: "INTERNAL_ERROR", Message: "服务暂时不可用，请稍后重试"}
	switch {
	case errors.Is(err, errUnauthenticated), errors.Is(err, walletapp.ErrInvalidAccountRef):
		status = http.StatusUnauthorized
		body = errorResponse{Code: "UNAUTHENTICATED", Message: "请先登录再兑换"}
	case errors.Is(err, walletapp.ErrCodeInvalid), errors.Is(err, code.ErrInvalidCode):
		status = http.StatusNotFound
		body = errorResponse{Code: "CODE_INVALID", Message: "这个码不对，或已经作废"}
	case errors.Is(err, walletapp.ErrCodeUsed):
		status = http.StatusConflict
		body = errorResponse{Code: "CODE_USED", Message: "这个码已经用过了"}
	default:
		s.logger.ErrorContext(r.Context(), "redeem code failed",
			"request_id", requestIDFrom(r.Context()),
			"error", err,
		)
	}
	writeJSON(w, status, body)
}
