package conversation

import "time"

// Trigger 是发起一轮的触发方式。
type Trigger string

const (
	// TriggerQuestion 是使用者提题。
	TriggerQuestion Trigger = "question"
	// TriggerFollowup 是使用者追问。
	TriggerFollowup Trigger = "followup"
	// TriggerMention 是使用者点名某位智者。
	TriggerMention Trigger = "mention"
)

// RoundStatus 是一轮的状态。
type RoundStatus string

const (
	// RoundGenerating 表示本轮正在生成。
	RoundGenerating RoundStatus = "generating"
	// RoundPaused 表示本轮因中断暂停，等待使用者选择。
	RoundPaused RoundStatus = "paused"
	// RoundSettled 表示本轮已经结束。
	RoundSettled RoundStatus = "settled"
	// RoundHalted 表示本轮被提前终止。
	RoundHalted RoundStatus = "halted"
)

// Round 是一次提问以及它引发的全部应答。
type Round struct {
	ID             string
	ConversationID string
	Seq            int
	RequestID      string
	Trigger        Trigger
	MentionSageID  *int
	UserInput      string
	Status         RoundStatus
	ChargedCount   int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	SettledAt      *time.Time
}
