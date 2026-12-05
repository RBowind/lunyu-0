package conversation_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

type faultRepository struct {
	*fakeRepository
	getRoundErr        error
	getConversationErr error
	getMessageErr      error
	listMessagesErr    error
	resumeErr          error
	reopenErr          error
	markErr            error
	appendErr          error
	finalizeErr        error
	settleErr          error
}

func (f *faultRepository) GetRound(
	ctx context.Context, roundID string,
) (conversation.Round, bool, error) {
	if f.getRoundErr != nil {
		return conversation.Round{}, false, f.getRoundErr
	}
	return f.fakeRepository.GetRound(ctx, roundID)
}

func (f *faultRepository) GetConversation(
	ctx context.Context, id string,
) (conversation.Conversation, bool, error) {
	if f.getConversationErr != nil {
		return conversation.Conversation{}, false, f.getConversationErr
	}
	return f.fakeRepository.GetConversation(ctx, id)
}

func (f *faultRepository) GetMessage(
	ctx context.Context, messageID string,
) (conversation.Message, bool, error) {
	if f.getMessageErr != nil {
		return conversation.Message{}, false, f.getMessageErr
	}
	return f.fakeRepository.GetMessage(ctx, messageID)
}

func (f *faultRepository) ListRoundMessages(
	ctx context.Context, roundID string,
) ([]conversation.Message, error) {
	if f.listMessagesErr != nil {
		return nil, f.listMessagesErr
	}
	return f.fakeRepository.ListRoundMessages(ctx, roundID)
}

func (f *faultRepository) ResumeRound(
	ctx context.Context, roundID, messageID string, at time.Time,
) error {
	if f.resumeErr != nil {
		return f.resumeErr
	}
	return f.fakeRepository.ResumeRound(ctx, roundID, messageID, at)
}

func (f *faultRepository) ReopenRound(ctx context.Context, roundID string, at time.Time) error {
	if f.reopenErr != nil {
		return f.reopenErr
	}
	return f.fakeRepository.ReopenRound(ctx, roundID, at)
}

func (f *faultRepository) MarkMessageSpeaking(
	ctx context.Context, messageID string, at time.Time,
) error {
	if f.markErr != nil {
		return f.markErr
	}
	return f.fakeRepository.MarkMessageSpeaking(ctx, messageID, at)
}

func (f *faultRepository) AppendMessageText(
	ctx context.Context, messageID, text string,
) error {
	if f.appendErr != nil {
		return f.appendErr
	}
	return f.fakeRepository.AppendMessageText(ctx, messageID, text)
}

func (f *faultRepository) FinalizeMessage(
	ctx context.Context, messageID string, status conversation.MessageStatus,
) error {
	if f.finalizeErr != nil {
		return f.finalizeErr
	}
	return f.fakeRepository.FinalizeMessage(ctx, messageID, status)
}

func (f *faultRepository) SettleRound(
	ctx context.Context,
	roundID string,
	status conversation.RoundStatus,
	chargedCount int,
	at time.Time,
) error {
	if f.settleErr != nil {
		return f.settleErr
	}
	return f.fakeRepository.SettleRound(ctx, roundID, status, chargedCount, at)
}

type faultSink struct {
	*eventRecorder
	seatStartErr error
	seatDoneErr  error
	pausedErr    error
	deltaErr     error
	settledErr   error
}

func (s *faultSink) SeatStart(messageID string, seat, sageID int) error {
	if s.seatStartErr != nil {
		return s.seatStartErr
	}
	return s.eventRecorder.SeatStart(messageID, seat, sageID)
}

func (s *faultSink) SeatDone(
	messageID string,
	status conversation.MessageStatus,
	firstTextAt *time.Time,
) error {
	if s.seatDoneErr != nil {
		return s.seatDoneErr
	}
	return s.eventRecorder.SeatDone(messageID, status, firstTextAt)
}

func (s *faultSink) RoundPaused(roundID, messageID string) error {
	if s.pausedErr != nil {
		return s.pausedErr
	}
	return s.eventRecorder.RoundPaused(roundID, messageID)
}

func (s *faultSink) Delta(messageID, text string) error {
	if s.deltaErr != nil {
		return s.deltaErr
	}
	return s.eventRecorder.Delta(messageID, text)
}

func (s *faultSink) RoundSettled(
	roundID string,
	status conversation.RoundStatus,
	chargedCount int,
	balanceFish *int64,
) error {
	if s.settledErr != nil {
		return s.settledErr
	}
	return s.eventRecorder.RoundSettled(roundID, status, chargedCount, balanceFish)
}

func seedPausedSingle(repository *fakeRepository, roundID, messageID string) {
	sageID := 3
	seat := 1
	at := testNow
	repository.roundStates[roundID] = conversation.Round{
		ID: roundID, ConversationID: "conv-1", Seq: 1, RequestID: "req-1",
		Trigger: conversation.TriggerQuestion, UserInput: "一个人怎样才算想清楚？",
		Status: conversation.RoundPaused, ChargedCount: 1,
		CreatedAt: testNow, UpdatedAt: testNow,
	}
	repository.storedMessages[messageID] = conversation.Message{
		ID: messageID, ConversationID: "conv-1", RoundID: roundID, Seq: 2,
		Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
		Content: "你", Status: conversation.MessageCut, FirstTextAt: &at, CreatedAt: testNow,
	}
}

func clearFirstText(repository *fakeRepository, messageID string) {
	message := repository.storedMessages[messageID]
	message.FirstTextAt = nil
	repository.storedMessages[messageID] = message
}

func seedPausedGroup(repository *fakeRepository) {
	roundID := "round-group"
	repository.conversation = groupConversation()
	repository.conversation.Seats = councilSeatIDs()
	repository.conversationFound = true
	repository.roundStates[roundID] = conversation.Round{
		ID: roundID, ConversationID: "conv-group", Seq: 1, RequestID: "req-group",
		Trigger: conversation.TriggerQuestion, UserInput: "一个人怎样才算想清楚？",
		Status: conversation.RoundPaused, ChargedCount: 1,
		CreatedAt: testNow, UpdatedAt: testNow,
	}
	at := testNow
	for index, item := range []struct {
		id      string
		sageID  int
		seat    int
		content string
		status  conversation.MessageStatus
		first   *time.Time
	}{
		{"reply-1", 3, 1, "仁者爱人。", conversation.MessageDone, &at},
		{"reply-2", 4, 2, "道可", conversation.MessageCut, &at},
		{"reply-3", 1, 3, "", conversation.MessageThinking, nil},
	} {
		sageID := item.sageID
		seat := item.seat
		repository.storedMessages[item.id] = conversation.Message{
			ID: item.id, ConversationID: "conv-group", RoundID: roundID, Seq: index + 2,
			Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
			Content: item.content, Status: item.status, FirstTextAt: item.first, CreatedAt: testNow,
		}
	}
}

func newPausedSingleUse(
	repository app.Repository,
	generator app.Generator,
	billing app.Billing,
	config app.StreamConfig,
) *app.ContinueRound {
	sages := &fakeSages{byID: map[int]app.SageProfile{
		3: {ID: 3, Name: "孔子", Persona: "你是孔子。"},
	}}
	return app.NewContinueRound(repository, sages, billing, generator, fakeClock{now: testNow}, config)
}

func groupSages() *fakeSages {
	return &fakeSages{byID: map[int]app.SageProfile{
		3: {ID: 3, Name: "孔子", Persona: "你是孔子。"},
		4: {ID: 4, Name: "老子", Persona: "你是老子。"},
		1: {ID: 1, Name: "苏格拉底", Persona: "你是苏格拉底。"},
	}}
}

var _ = Describe("续写的数据访问故障", func() {
	const (
		roundID   = "round-1"
		replyID   = "reply-1"
		groupID   = "round-group"
		groupSeat = "reply-2"
	)

	var (
		base       *fakeRepository
		repository *faultRepository
		owner      conversation.Owner
	)

	BeforeEach(func() {
		base = newFakeRepository()
		base.conversation = singleConversation()
		base.conversationFound = true
		seedPausedSingle(base, roundID, replyID)
		repository = &faultRepository{fakeRepository: base}
		owner = conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"}
	})

	It("空轮标识被拒绝", func() {
		use := newPausedSingleUse(repository, &fakeGenerator{}, newFakeBilling(), app.StreamConfig{})

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, Action: app.ContinueNext,
		}, &eventRecorder{})

		Expect(err).To(MatchError(app.ErrInvalidInput))
	})

	It("读取轮失败时原样返回", func() {
		repository.getRoundErr = errors.New("round query failed")
		use := newPausedSingleUse(repository, &fakeGenerator{}, newFakeBilling(), app.StreamConfig{})

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueNext,
		}, &eventRecorder{})

		Expect(err).To(MatchError("round query failed"))
	})

	It("读取会话失败时原样返回", func() {
		repository.getConversationErr = errors.New("conversation query failed")
		use := newPausedSingleUse(repository, &fakeGenerator{}, newFakeBilling(), app.StreamConfig{})

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueNext,
		}, &eventRecorder{})

		Expect(err).To(MatchError("conversation query failed"))
	})

	It("会话类型不在支持范围时拒绝", func() {
		base.conversation.Kind = "unknown"
		use := newPausedSingleUse(repository, &fakeGenerator{}, newFakeBilling(), app.StreamConfig{})

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueNext,
		}, &eventRecorder{})

		Expect(err).To(MatchError(app.ErrUnsupportedKind))
	})

	It("单聊结清写库失败时原样返回", func() {
		repository.settleErr = errors.New("settle failed")
		use := newPausedSingleUse(repository, &fakeGenerator{}, newFakeBilling(), app.StreamConfig{})

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueNext,
		}, &eventRecorder{})

		Expect(err).To(MatchError("settle failed"))
	})

	It("读取中断应答失败时原样返回", func() {
		repository.getMessageErr = errors.New("message query failed")
		use := newPausedSingleUse(repository, &fakeGenerator{}, newFakeBilling(), app.StreamConfig{})

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, &eventRecorder{})

		Expect(err).To(MatchError("message query failed"))
	})

	It("会话与应答都没有智者标识时拒绝", func() {
		base.conversation.SageID = nil
		message := base.storedMessages[replyID]
		message.SageID = nil
		base.storedMessages[replyID] = message
		use := newPausedSingleUse(repository, &fakeGenerator{}, newFakeBilling(), app.StreamConfig{})

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, &eventRecorder{})

		Expect(err).To(MatchError(app.ErrUnsupportedKind))
	})

	It("读取智者失败时原样返回", func() {
		sages := &fakeSages{err: errors.New("sage directory failed")}
		use := app.NewContinueRound(
			repository, sages, newFakeBilling(), &fakeGenerator{}, fakeClock{now: testNow}, app.StreamConfig{},
		)

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, &eventRecorder{})

		Expect(err).To(MatchError("sage directory failed"))
	})

	It("恢复轮失败时原样返回", func() {
		repository.resumeErr = errors.New("resume failed")
		use := newPausedSingleUse(repository, &fakeGenerator{}, newFakeBilling(), app.StreamConfig{})

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, &eventRecorder{})

		Expect(err).To(MatchError("resume failed"))
	})

	It("群聊读取应答列表失败时原样返回", func() {
		seedPausedGroup(base)
		repository.listMessagesErr = errors.New("message list failed")
		use := app.NewContinueRound(
			repository, groupSages(), newFakeBilling(), &fakeGenerator{}, fakeClock{now: testNow},
			app.StreamConfig{},
		)

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: groupID, Action: app.ContinueNext,
		}, &eventRecorder{})

		Expect(err).To(MatchError("message list failed"))
	})

	It("群聊重试缺应答标识时拒绝", func() {
		seedPausedGroup(base)
		use := app.NewContinueRound(
			repository, groupSages(), newFakeBilling(), &fakeGenerator{}, fakeClock{now: testNow},
			app.StreamConfig{},
		)

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: groupID, Action: app.ContinueRetry,
		}, &eventRecorder{})

		Expect(err).To(MatchError(app.ErrInvalidInput))
	})

	It("群聊重试读应答失败时原样返回", func() {
		seedPausedGroup(base)
		repository.getMessageErr = errors.New("group message failed")
		use := app.NewContinueRound(
			repository, groupSages(), newFakeBilling(), &fakeGenerator{}, fakeClock{now: testNow},
			app.StreamConfig{},
		)

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: groupID, Action: app.ContinueRetry, MessageID: groupSeat,
		}, &eventRecorder{})

		Expect(err).To(MatchError("group message failed"))
	})

	It("群聊中断应答没有智者标识时拒绝", func() {
		seedPausedGroup(base)
		message := base.storedMessages[groupSeat]
		message.SageID = nil
		base.storedMessages[groupSeat] = message
		use := app.NewContinueRound(
			repository, groupSages(), newFakeBilling(), &fakeGenerator{}, fakeClock{now: testNow},
			app.StreamConfig{},
		)

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: groupID, Action: app.ContinueRetry, MessageID: groupSeat,
		}, &eventRecorder{})

		Expect(err).To(MatchError(app.ErrUnsupportedKind))
	})

	It("群聊重试恢复轮失败时原样返回", func() {
		seedPausedGroup(base)
		repository.resumeErr = errors.New("group resume failed")
		use := app.NewContinueRound(
			repository, groupSages(), newFakeBilling(), &fakeGenerator{}, fakeClock{now: testNow},
			app.StreamConfig{},
		)

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: groupID, Action: app.ContinueRetry, MessageID: groupSeat,
		}, &eventRecorder{})

		Expect(err).To(MatchError("group resume failed"))
	})

	It("群聊让下一位时重开轮失败原样返回", func() {
		seedPausedGroup(base)
		repository.reopenErr = errors.New("group reopen failed")
		use := app.NewContinueRound(
			repository, groupSages(), newFakeBilling(), &fakeGenerator{}, fakeClock{now: testNow},
			app.StreamConfig{},
		)

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: groupID, Action: app.ContinueNext,
		}, &eventRecorder{})

		Expect(err).To(MatchError("group reopen failed"))
	})
})

var _ = Describe("续写流的中途故障", func() {
	const (
		roundID = "round-1"
		replyID = "reply-1"
	)

	var (
		repository *faultRepository
		owner      conversation.Owner
	)

	BeforeEach(func() {
		base := newFakeRepository()
		base.conversation = singleConversation()
		base.conversationFound = true
		seedPausedSingle(base, roundID, replyID)
		repository = &faultRepository{fakeRepository: base}
		owner = conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"}
	})

	It("开头发送失败时该位定稿中断并暂停", func() {
		sink := &faultSink{eventRecorder: &eventRecorder{}, seatStartErr: errors.New("client gone")}
		use := newPausedSingleUse(repository, &fakeGenerator{}, newFakeBilling(), app.StreamConfig{})

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageCut))
		Expect(repository.paused).To(ContainElement(roundID))
		Expect(sink.failures).To(HaveLen(1))
	})

	It("生成器无法启动时该位定稿中断并暂停", func() {
		generator := &fakeGenerator{err: errors.New("dial failed")}
		use := newPausedSingleUse(repository, generator, newFakeBilling(), app.StreamConfig{})
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageCut))
		Expect(sink.paused).To(HaveLen(1))
		Expect(sink.failures).NotTo(BeEmpty())
	})

	It("空流沿用已保存正文完成", func() {
		clearFirstText(repository.fakeRepository, replyID)
		use := newPausedSingleUse(repository, &fakeGenerator{}, newFakeBilling(), app.StreamConfig{})
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageDone))
		Expect(sink.settled).To(HaveLen(1))
	})

	It("空分片不写正文", func() {
		generator := &fakeGenerator{chunks: []app.Delta{{Text: ""}, {Text: "问"}}}
		use := newPausedSingleUse(repository, generator, newFakeBilling(), app.StreamConfig{})
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.storedMessages[replyID].Content).To(Equal("你问"))
		Expect(sink.deltas).To(Equal([]string{"问"}))
	})

	It("群聊续写计费失败时不发正文并保持中断", func() {
		seedPausedGroup(repository.fakeRepository)
		clearFirstText(repository.fakeRepository, "reply-2")
		billing := newFakeBilling()
		billing.chargeErr = errors.New("wallet unavailable")
		generator := &fakeGenerator{chunks: []app.Delta{{Text: "问"}}}
		use := app.NewContinueRound(
			repository, groupSages(), billing, generator, fakeClock{now: testNow}, app.StreamConfig{},
		)
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: "round-group", Action: app.ContinueRetry, MessageID: "reply-2",
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(sink.deltas).To(BeEmpty())
		Expect(repository.finalized["reply-2"]).To(Equal(conversation.MessageCut))
		Expect(sink.paused).To(HaveLen(1))
	})

	It("群聊续写余额不足时该位中断且本轮直接结清", func() {
		seedPausedGroup(repository.fakeRepository)
		clearFirstText(repository.fakeRepository, "reply-2")
		billing := newFakeBilling()
		billing.failAt = 1
		generator := &fakeGenerator{chunks: []app.Delta{{Text: "问"}}}
		use := app.NewContinueRound(
			repository, groupSages(), billing, generator, fakeClock{now: testNow}, app.StreamConfig{},
		)
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: "round-group", Action: app.ContinueRetry, MessageID: "reply-2",
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.finalized["reply-2"]).To(Equal(conversation.MessageCut))
		Expect(repository.settled).NotTo(BeNil())
		Expect(repository.settled.status).To(Equal(conversation.RoundHalted))
		Expect(sink.settled).To(HaveLen(1))
	})

	It("群聊续写标记首字失败时保持中断", func() {
		seedPausedGroup(repository.fakeRepository)
		clearFirstText(repository.fakeRepository, "reply-2")
		repository.markErr = errors.New("mark failed")
		generator := &fakeGenerator{chunks: []app.Delta{{Text: "问"}}}
		use := app.NewContinueRound(
			repository, groupSages(), newFakeBilling(), generator, fakeClock{now: testNow},
			app.StreamConfig{},
		)
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: "round-group", Action: app.ContinueRetry, MessageID: "reply-2",
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(sink.deltas).To(BeEmpty())
		Expect(sink.paused).To(HaveLen(1))
	})

	It("追加正文失败时保持中断", func() {
		repository.appendErr = errors.New("append failed")
		generator := &fakeGenerator{chunks: []app.Delta{{Text: "问"}}}
		use := newPausedSingleUse(repository, generator, newFakeBilling(), app.StreamConfig{})
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(sink.deltas).To(BeEmpty())
		Expect(sink.paused).To(HaveLen(1))
	})

	It("正文发不出去时保留已写内容并暂停", func() {
		generator := &fakeGenerator{chunks: []app.Delta{{Text: "问"}}}
		use := newPausedSingleUse(repository, generator, newFakeBilling(), app.StreamConfig{})
		sink := &faultSink{eventRecorder: &eventRecorder{}, deltaErr: errors.New("client gone")}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.storedMessages[replyID].Content).To(Equal("你问"))
		Expect(sink.deltas).To(BeEmpty())
		Expect(repository.paused).To(ContainElement(roundID))
	})

	It("定稿写库失败时保持中断并暂停", func() {
		repository.finalizeErr = errors.New("finalize failed")
		generator := &fakeGenerator{chunks: []app.Delta{{Text: "问"}}}
		use := newPausedSingleUse(repository, generator, newFakeBilling(), app.StreamConfig{})
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.settled).To(BeNil())
		Expect(sink.paused).To(HaveLen(1))
	})

	It("结清写库失败时保持中断并暂停", func() {
		repository.settleErr = errors.New("settle failed")
		generator := &fakeGenerator{chunks: []app.Delta{{Text: "问"}}}
		use := newPausedSingleUse(repository, generator, newFakeBilling(), app.StreamConfig{})
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageCut))
		Expect(sink.paused).To(HaveLen(1))
	})

	It("完成事件发不出去时不再发结清", func() {
		generator := &fakeGenerator{chunks: []app.Delta{{Text: "问"}}}
		use := newPausedSingleUse(repository, generator, newFakeBilling(), app.StreamConfig{})
		sink := &faultSink{eventRecorder: &eventRecorder{}, seatDoneErr: errors.New("client gone")}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(sink.seatDone).To(BeEmpty())
		Expect(sink.settled).To(BeEmpty())
		Expect(repository.paused).To(BeEmpty())
	})

	It("轮末读余额失败时不下发余额但记日志", func() {
		billing := newFakeBilling()
		billing.balanceErr = errors.New("balance read failed")
		generator := &fakeGenerator{chunks: []app.Delta{{Text: "问"}}}
		use := newPausedSingleUse(
			repository, generator, billing,
			app.StreamConfig{Logger: slog.New(slog.NewTextHandler(os.Stderr, nil))},
		)
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].balanceFish).To(BeNil())
		Expect(billing.balanceCalls).To(HaveLen(1))
	})

	It("首字超时后保持中断并暂停", func() {
		use := newPausedSingleUse(
			repository, silentGenerator{}, newFakeBilling(),
			app.StreamConfig{FirstTokenTimeout: 10 * time.Millisecond},
		)
		clearFirstText(repository.fakeRepository, replyID)
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(sink.paused).To(HaveLen(1))
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageCut))
	})

	It("整体超时后保留已写正文并暂停", func() {
		use := newPausedSingleUse(
			repository, blockingGenerator{}, newFakeBilling(),
			app.StreamConfig{TotalTimeout: 20 * time.Millisecond},
		)
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(sink.deltas).To(Equal([]string{"你"}))
		Expect(sink.paused).To(HaveLen(1))
		Expect(repository.storedMessages[replyID].Content).To(Equal("你你"))
	})

	It("客户端取消后续写后仍能定稿与暂停", func() {
		ctx, cancel := context.WithCancel(context.Background())
		sink := &eventRecorder{onDelta: cancel}
		use := newPausedSingleUse(repository, blockingGenerator{}, newFakeBilling(), app.StreamConfig{})

		err := use.Execute(ctx, app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageCut))
		Expect(repository.paused).To(ContainElement(roundID))
	})

	It("群聊续写首字超时后余下座位不生成", func() {
		seedPausedGroup(repository.fakeRepository)
		clearFirstText(repository.fakeRepository, "reply-2")
		use := app.NewContinueRound(
			repository, groupSages(), newFakeBilling(), silentGenerator{},
			fakeClock{now: testNow}, app.StreamConfig{FirstTokenTimeout: 10 * time.Millisecond},
		)
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: "round-group", Action: app.ContinueRetry, MessageID: "reply-2",
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.finalized["reply-2"]).To(Equal(conversation.MessageCut))
		Expect(sink.paused).To(HaveLen(1))
		Expect(generatorNotStarted(sink)).To(BeTrue())
	})

	It("群聊续写整体超时后保留已写正文并暂停", func() {
		seedPausedGroup(repository.fakeRepository)
		clearFirstText(repository.fakeRepository, "reply-2")
		use := app.NewContinueRound(
			repository, groupSages(), newFakeBilling(), blockingGenerator{},
			fakeClock{now: testNow}, app.StreamConfig{TotalTimeout: 20 * time.Millisecond},
		)
		sink := &eventRecorder{}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: "round-group", Action: app.ContinueRetry, MessageID: "reply-2",
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(sink.deltas).To(Equal([]string{"你"}))
		Expect(repository.storedMessages["reply-2"].Content).To(Equal("道可你"))
		Expect(sink.paused).To(HaveLen(1))
	})

	It("群聊续写时客户端取消仍能定稿与暂停", func() {
		seedPausedGroup(repository.fakeRepository)
		ctx, cancel := context.WithCancel(context.Background())
		sink := &eventRecorder{onDelta: cancel}
		use := app.NewContinueRound(
			repository, groupSages(), newFakeBilling(), blockingGenerator{},
			fakeClock{now: testNow}, app.StreamConfig{},
		)

		err := use.Execute(ctx, app.ContinueRoundInput{
			Owner: owner, RoundID: "round-group", Action: app.ContinueRetry, MessageID: "reply-2",
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.finalized["reply-2"]).To(Equal(conversation.MessageCut))
		Expect(repository.paused).To(ContainElement("round-group"))
	})
})

func generatorNotStarted(sink *eventRecorder) bool {
	for _, start := range sink.seatStarts {
		if start.messageID == "reply-3" {
			return false
		}
	}
	return true
}
