package conversation

import (
	"context"

	"lunyu/internal/domain/conversation"
)

// OpenResult 是建会话或取回已有会话的结果。
type OpenResult struct {
	Conversation conversation.Conversation
	Created      bool
}

// OpenConversation 按私聊对象取最近活跃会话，没有则新建。
type OpenConversation struct {
	repository Repository
	sages      SageDirectory
	clock      Clock
}

// NewOpenConversation 装配取回或新建会话的用例。
func NewOpenConversation(repository Repository, sages SageDirectory, clock Clock) *OpenConversation {
	return &OpenConversation{repository: repository, sages: sages, clock: clock}
}

// Execute 返回归属方与私聊对象之间的会话；群聊每次新建。
func (uc *OpenConversation) Execute(ctx context.Context, owner conversation.Owner, kind conversation.Kind, sageID *int) (OpenResult, error) {
	switch kind {
	case conversation.KindSingle:
		if sageID == nil || *sageID <= 0 {
			return OpenResult{}, ErrInvalidInput
		}
		if _, err := uc.sages.OnlineSage(ctx, *sageID); err != nil {
			return OpenResult{}, err
		}
		existing, found, err := uc.repository.FindLatestSingle(ctx, owner, *sageID)
		if err != nil {
			return OpenResult{}, err
		}
		if found {
			return OpenResult{Conversation: existing, Created: false}, nil
		}
		now := uc.clock.Now()
		created := conversation.Conversation{
			ID:             NewID(),
			Kind:           conversation.KindSingle,
			OwnerType:      owner.Type,
			OwnerKey:       owner.Key,
			SageID:         sageID,
			CreatedAt:      now,
			LastActivityAt: now,
		}
		if err := uc.repository.CreateConversation(ctx, created); err != nil {
			return OpenResult{}, err
		}
		return OpenResult{Conversation: created, Created: true}, nil
	case conversation.KindGroup:
		now := uc.clock.Now()
		created := conversation.Conversation{
			ID:             NewID(),
			Kind:           conversation.KindGroup,
			OwnerType:      owner.Type,
			OwnerKey:       owner.Key,
			CreatedAt:      now,
			LastActivityAt: now,
		}
		if err := uc.repository.CreateConversation(ctx, created); err != nil {
			return OpenResult{}, err
		}
		return OpenResult{Conversation: created, Created: true}, nil
	default:
		return OpenResult{}, ErrInvalidInput
	}
}
