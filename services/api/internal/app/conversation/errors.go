// Package conversation 定义会话上下文的应用用例与外部端口。
package conversation

import (
	"errors"

	domainconversation "lunyu/internal/domain/conversation"
)

var (
	// ErrSageOffline 表示智者不存在或已下架。
	ErrSageOffline = errors.New("sage offline")
	// ErrConversationNotFound 表示会话不存在，或不属于当前归属方。
	ErrConversationNotFound = errors.New("conversation not found")
	// ErrRoundInProgress 表示同一请求重复提交，或同一会话已有轮在生成。
	ErrRoundInProgress = errors.New("round in progress")
	// ErrInvalidInput 表示请求缺少必要字段，或输入归一后为空。
	ErrInvalidInput = errors.New("invalid input")
	// ErrUnsupportedTrigger 表示本轮还不支持的触发方式。
	ErrUnsupportedTrigger = errors.New("unsupported trigger")
	// ErrUnsupportedKind 表示本轮还不支持的会话类型。
	ErrUnsupportedKind = errors.New("unsupported kind")
	// ErrGuestExhausted 表示游客设备或出口的免费次数已经用完。
	ErrGuestExhausted = errors.New("guest exhausted")
	// ErrProfileIncomplete 表示账号还没填完资料，不能开轮。
	ErrProfileIncomplete = errors.New("profile incomplete")
	// ErrMatchEmpty 表示按话题选不出足够的在线智者。
	ErrMatchEmpty = domainconversation.ErrMatchEmpty
	// ErrMentionNotInSeats 表示被点名的智者不在当轮阵容里。
	ErrMentionNotInSeats = errors.New("mention not in seats")
	// ErrRoundNotPaused 表示该轮不在暂停态，不能续写。
	ErrRoundNotPaused = errors.New("round not paused")
	// ErrMessageNotFound 表示消息不存在，或不属于该轮、不是可续写的中断应答。
	ErrMessageNotFound = errors.New("message not found")
	// ErrQuotaInsufficient 表示账号余额不足一条应答，不能开轮。
	ErrQuotaInsufficient = errors.New("quota insufficient")
	// ErrRoundStateConflict 表示这一轮已经不在可迁移的状态上，写回被状态守卫拒绝。
	ErrRoundStateConflict = errors.New("round state conflict")
)
