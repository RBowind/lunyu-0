package conversation

import "time"

// Role 是消息的发出方。
type Role string

const (
	// RoleUser 是使用者写下的消息。
	RoleUser Role = "user"
	// RoleSage 是智者应答的消息。
	RoleSage Role = "sage"
)

// MessageStatus 是一条消息的状态。
type MessageStatus string

const (
	// MessageThinking 表示应答占位行已落库，还没有正文。
	MessageThinking MessageStatus = "thinking"
	// MessageSpeaking 表示已经出现首个字，正在生成。
	MessageSpeaking MessageStatus = "speaking"
	// MessageDone 表示该条已经定稿。
	MessageDone MessageStatus = "done"
	// MessageCut 表示该条在未写完时被定稿。
	MessageCut MessageStatus = "cut"
)

// Message 是会话里的一条消息。
type Message struct {
	ID             string
	ConversationID string
	RoundID        string
	Seq            int
	Role           Role
	SageID         *int
	SeatOrder      *int
	Content        string
	Status         MessageStatus
	FirstTextAt    *time.Time
	CreatedAt      time.Time
}
