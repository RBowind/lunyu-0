package conversation

import (
	"context"

	"lunyu/internal/domain/conversation"
)

const (
	defaultPageSize = 30
	maxPageSize     = 100
)

// ListMessagesInput 是一次历史分页请求。
type ListMessagesInput struct {
	Owner          conversation.Owner
	ConversationID string
	Before         *int
	Limit          int
}

// MessagePage 是一页按序号倒序排列的消息。
type MessagePage struct {
	Items      []conversation.Message
	NextBefore *int
	HasMore    bool
}

// ListMessages 读取会话最近一页消息。
type ListMessages struct {
	repository Repository
}

// NewListMessages 装配历史分页用例。
func NewListMessages(repository Repository) *ListMessages {
	return &ListMessages{repository: repository}
}

// Execute 返回归属方名下会话的一页消息。
func (uc *ListMessages) Execute(ctx context.Context, input ListMessagesInput) (MessagePage, error) {
	limit := input.Limit
	switch {
	case limit < 0 || limit > maxPageSize:
		return MessagePage{}, ErrInvalidInput
	case limit == 0:
		limit = defaultPageSize
	}

	item, found, err := uc.repository.GetConversation(ctx, input.ConversationID)
	if err != nil {
		return MessagePage{}, err
	}
	if !found || !item.BelongsTo(input.Owner) {
		return MessagePage{}, ErrConversationNotFound
	}

	items, err := uc.repository.ListMessages(ctx, input.ConversationID, input.Before, limit+1)
	if err != nil {
		return MessagePage{}, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	if items == nil {
		items = []conversation.Message{}
	}
	page := MessagePage{Items: items, HasMore: hasMore}
	if len(items) > 0 {
		oldest := items[len(items)-1].Seq
		page.NextBefore = &oldest
	}
	return page, nil
}
