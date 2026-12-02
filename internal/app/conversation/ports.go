package conversation

import (
	"context"
	"net/netip"
	"time"

	"lunyu/internal/domain/conversation"
)

// Clock 返回业务时间的唯一来源。
type Clock interface {
	Now() time.Time
}

// SageProfile 是生成应答所需的最小智者档案。
type SageProfile struct {
	ID       int
	Name     string
	Title    string
	Welcome  string
	Persona  string
	Thoughts []string
}

// SageDirectory 读取在线智者档案；不存在或已下架返回 ErrSageOffline。
type SageDirectory interface {
	OnlineSage(ctx context.Context, id int) (SageProfile, error)
	OnlineSages(ctx context.Context) ([]SageProfile, error)
}

// SeatAssignment 是阵容里的一席。
type SeatAssignment struct {
	Seat   int
	SageID int
}

// MatchRequest 是一次按话题选人的输入。
type MatchRequest struct {
	Topic      string
	Candidates []SageProfile
}

// SeatMatcher 是模型端口的选人能力，按话题从在线智者里挑出若干位。
type SeatMatcher interface {
	MatchSeats(ctx context.Context, request MatchRequest) ([]int, error)
}

// ProfileGate 判定账号是否已补齐资料；未登录的游客不经过这道关。
type ProfileGate interface {
	ProfileCompleted(ctx context.Context, accountRef string) (bool, error)
}

// Delta 是生成器送出的一片正文；Err 非空表示上游中断。
type Delta struct {
	Text string
	Err  error
}

// SeatSpeech 是本轮里已经说完的一席。
type SeatSpeech struct {
	Seat     int
	SageName string
	Text     string
}

// RoundContext 是追问与点名带给生成方的上一轮上下文：上一轮的话题与当轮阵容。
type RoundContext struct {
	Trigger conversation.Trigger
	Topic   string
	Seats   []string
}

// GenerateRequest 是一次生成所需的人格与输入。
// Written 是续写前已经保存的正文，生成方从这段正文之后接着写。
// Earlier 是本轮前面各席已落定的正文，按座位顺序排列，群聊顺序生成时逐席累加。
// Context 只在追问与点名时出现，带上上一轮的话题与当轮阵容。
// Seat 是本席在当轮阵容里的座位号，供假实现按座位脚本化。
type GenerateRequest struct {
	Sage    SageProfile
	Input   string
	Written string
	Earlier []SeatSpeech
	History []conversation.Message
	Context *RoundContext
	Seat    int
}

// Generator 是文本生成端口，流式返回正文分片。
type Generator interface {
	Generate(ctx context.Context, request GenerateRequest) (<-chan Delta, error)
}

// Repository 保存会话、轮次与消息。
type Repository interface {
	FindLatestSingle(ctx context.Context, owner conversation.Owner, sageID int) (conversation.Conversation, bool, error)
	CreateConversation(ctx context.Context, item conversation.Conversation) error
	GetConversation(ctx context.Context, id string) (conversation.Conversation, bool, error)

	LatestRound(ctx context.Context, conversationID string) (conversation.Round, bool, error)
	FindRoundByRequestID(ctx context.Context, conversationID, requestID string) (conversation.Round, bool, error)
	GetRound(ctx context.Context, roundID string) (conversation.Round, bool, error)
	GetMessage(ctx context.Context, messageID string) (conversation.Message, bool, error)
	ListRoundMessages(ctx context.Context, roundID string) ([]conversation.Message, error)
	HasGeneratingRound(ctx context.Context, conversationID string) (bool, error)
	// CreateRound 在同一事务里写入本轮、使用者消息与应答占位；claim 非空时游客次数的判定与扣减也在这条事务里。
	CreateRound(ctx context.Context, round conversation.Round, userMessage, reply conversation.Message, claim *GuestQuotaClaim) (conversation.Round, conversation.Message, conversation.Message, error)
	// CreateGroupRound 与 CreateRound 相同，另外定下当轮阵容；claim 的语义相同。
	CreateGroupRound(ctx context.Context, round conversation.Round, userMessage conversation.Message, replies []conversation.Message, seats []int, claim *GuestQuotaClaim) (conversation.Round, conversation.Message, []conversation.Message, error)
	ResumeRound(ctx context.Context, roundID, messageID string, at time.Time) error
	ReopenRound(ctx context.Context, roundID string, at time.Time) error
	MarkMessageSpeaking(ctx context.Context, messageID string, at time.Time) error
	AppendMessageText(ctx context.Context, messageID, text string) error
	FinalizeMessage(ctx context.Context, messageID string, status conversation.MessageStatus) error
	SettleRound(ctx context.Context, roundID string, status conversation.RoundStatus, chargedCount int, at time.Time) error
	PauseRound(ctx context.Context, roundID string, chargedCount int, at time.Time) error
	// ReclaimStaleRounds 把会话里暂停的轮与超时仍在生成中的轮一并终止；未定稿的应答定稿为中断。
	ReclaimStaleRounds(ctx context.Context, conversationID string, staleBefore, at time.Time) error
	// TouchRound 刷新生成中的轮的 updated_at，供残留判定使用。
	TouchRound(ctx context.Context, roundID string, at time.Time) error
	ListMessages(ctx context.Context, conversationID string, before *int, limit int) ([]conversation.Message, error)
}

// GuestQuotaClaim 是一次游客免费次数的扣减凭据；判定与扣减随建轮写在同一事务里。
type GuestQuotaClaim struct {
	DeviceID string
	IP       netip.Addr
	At       time.Time
}

// GuestQuota 把设备与出口换一次扣减凭据；实现只拼凭据，不写库。
type GuestQuota interface {
	Claim(ctx context.Context, deviceID string, ip netip.Addr, now time.Time) (*GuestQuotaClaim, error)
}

// GuestQuotaReader 读游客当前剩余次数，供资料接口下发。
type GuestQuotaReader interface {
	Remaining(ctx context.Context, deviceID string, ip netip.Addr, now time.Time) (int, error)
}

// RoundQuota 是开轮前的次数闸门；账号归属返回空凭据，不消耗次数。
type RoundQuota interface {
	Claim(ctx context.Context, target conversation.Conversation, ip netip.Addr) (*GuestQuotaClaim, error)
}

// Billing 是会话上下文对钱包上下文的端口：开轮前判余额，首字时按条计费，轮末读余额。
type Billing interface {
	// CanAfford 报告该账号的余额够不够一条应答。
	CanAfford(ctx context.Context, accountRef string) (bool, error)
	// ChargeAnswer 在首字到达时为一条应答计费；余额不足时流水不写，返回 false。
	ChargeAnswer(ctx context.Context, accountRef, roundID, messageID string, at time.Time) (bool, error)
	// Balance 读该账号当前余额，供轮末事件下发。
	Balance(ctx context.Context, accountRef string) (int64, error)
}

// EventSink 接收一轮里要送往客户端的事件；方法返回错误表示客户端已经断开。
type EventSink interface {
	Ack(roundID string, seq int, userMessageID string) error
	Seats(assignments []SeatAssignment) error
	SeatStart(messageID string, seat, sageID int) error
	Delta(messageID, text string) error
	SeatDone(messageID string, status conversation.MessageStatus, firstTextAt *time.Time) error
	// RoundPaused 声明本轮停在这一位的未说完处，流在此结束。
	RoundPaused(roundID, messageID string) error
	RoundSettled(roundID string, status conversation.RoundStatus, chargedCount int, balanceFish *int64) error
	Failure(code, message string) error
}
