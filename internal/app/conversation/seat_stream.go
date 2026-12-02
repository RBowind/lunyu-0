package conversation

import (
	"context"
	"strings"
	"time"

	"lunyu/internal/domain/conversation"
)

// seatStream 按座位顺序逐位推进一轮的生成；开轮与续轮共用同一套定稿与暂停规则。
type seatStream struct {
	repository Repository
	billing    Billing
	generator  Generator
	clock      Clock
}

func newSeatStream(repository Repository, billing Billing, generator Generator, clock Clock) *seatStream {
	return &seatStream{repository: repository, billing: billing, generator: generator, clock: clock}
}

// billingState 记录本轮按条计费的进度；游客没有这一份。
type billingState struct {
	accountRef string
	roundID    string
	charged    int
}

// newBillingState 只为账号建一份计费进度，游客不计费。
func newBillingState(owner conversation.Owner, roundID string) *billingState {
	if owner.Type != conversation.OwnerAccount {
		return nil
	}
	return &billingState{accountRef: owner.Key, roundID: roundID}
}

// resumeBillingState 接续暂停轮时沿用已经计费的条数，续写部分不再计费。
func resumeBillingState(owner conversation.Owner, roundID string, charged int) *billingState {
	state := newBillingState(owner, roundID)
	if state != nil {
		state.charged = charged
	}
	return state
}

// settleBalance 下发轮末余额；游客或读不出来时留空，客户端按未知处理。
func (s *seatStream) settleBalance(ctx context.Context, billing *billingState) *int64 {
	if billing == nil {
		return nil
	}
	balance, err := s.billing.Balance(ctx, billing.accountRef)
	if err != nil {
		return nil
	}
	return &balance
}

// run 按座位顺序逐位生成；任何一位没走完就停在本轮暂停或直接结清。
// earlier 是已经落定的前序正文，续轮从中间接着跑时由调用方带进来。
func (s *seatStream) run(
	ctx context.Context,
	round conversation.Round,
	replies []conversation.Message,
	seats []seat,
	userInput string,
	earlier []SeatSpeech,
	roundContext *RoundContext,
	announce bool,
	billing *billingState,
	sink EventSink,
) error {
	// 前面各席说完就把正文攒进来，后一席接着讲。
	for index, item := range seats {
		reply := replies[index]
		if announce {
			if err := sink.SeatStart(reply.ID, item.number, item.sage.ID); err != nil {
				s.abort(ctx, replies[index:], round.ID, chargedOf(billing))
				return nil
			}
		}
		written, ok := s.streamSeat(
			ctx, reply, replies[index+1:], item.sage, userInput, earlier, roundContext, billing, sink,
		)
		if !ok {
			return nil
		}
		earlier = append(earlier, SeatSpeech{Seat: item.number, SageName: item.sage.Name, Text: written})
	}

	at := s.clock.Now()
	if err := s.repository.SettleRound(ctx, round.ID, conversation.RoundSettled, chargedOf(billing), at); err != nil {
		s.pause(ctx, round.ID, chargedOf(billing))
		s.fail(sink, "UPSTREAM_FAILED", "这一轮没接住，已写的内容都留着。")
		return nil
	}
	return sink.RoundSettled(round.ID, conversation.RoundSettled, chargedOf(billing), s.settleBalance(ctx, billing))
}

func chargedOf(billing *billingState) int {
	if billing == nil {
		return 0
	}
	return billing.charged
}

// streamSeat 生成一位的正文；返回这一位已落定的正文，ok 为 false 表示本轮停在这里。
func (s *seatStream) streamSeat(
	ctx context.Context,
	reply conversation.Message,
	remaining []conversation.Message,
	sage SageProfile,
	userInput string,
	earlier []SeatSpeech,
	roundContext *RoundContext,
	billing *billingState,
	sink EventSink,
) (string, bool) {
	upstreamCtx, cancelUpstream := context.WithCancel(ctx)
	defer cancelUpstream()

	stream, err := s.generator.Generate(
		upstreamCtx,
		GenerateRequest{Sage: sage, Input: userInput, Earlier: earlier, Context: roundContext},
	)
	if err != nil {
		s.cutSeat(ctx, reply, nil, chargedOf(billing), sink, true)
		return "", false
	}

	var written strings.Builder
	var firstTextAt *time.Time
	for {
		select {
		case <-ctx.Done():
			cancelUpstream()
			s.abort(ctx, []conversation.Message{reply}, reply.RoundID, chargedOf(billing))
			return "", false
		case delta, ok := <-stream:
			if !ok {
				if !s.finishSeat(ctx, reply, firstTextAt, chargedOf(billing), sink) {
					return "", false
				}
				return written.String(), true
			}
			if delta.Err != nil {
				s.cutSeat(ctx, reply, firstTextAt, chargedOf(billing), sink, true)
				return "", false
			}
			if delta.Text == "" {
				continue
			}
			if firstTextAt == nil {
				at := s.clock.Now()
				// 首个字到达就计一条；余额不足时不收这段字，该位定稿中断、余下座位不再生成。
				if billing != nil {
					charged, err := s.billing.ChargeAnswer(ctx, billing.accountRef, billing.roundID, reply.ID, at)
					if err != nil {
						cancelUpstream()
						s.cutSeat(ctx, reply, nil, chargedOf(billing), sink, true)
						return "", false
					}
					if !charged {
						cancelUpstream()
						s.haltSeat(ctx, billing, reply, remaining, sink)
						return "", false
					}
					billing.charged++
				}
				if err := s.repository.MarkMessageSpeaking(ctx, reply.ID, at); err != nil {
					cancelUpstream()
					s.cutSeat(ctx, reply, nil, chargedOf(billing), sink, true)
					return "", false
				}
				firstTextAt = &at
			}
			if err := s.repository.AppendMessageText(ctx, reply.ID, delta.Text); err != nil {
				cancelUpstream()
				s.cutSeat(ctx, reply, firstTextAt, chargedOf(billing), sink, true)
				return "", false
			}
			written.WriteString(delta.Text)
			if err := sink.Delta(reply.ID, delta.Text); err != nil {
				cancelUpstream()
				s.abort(ctx, []conversation.Message{reply}, reply.RoundID, chargedOf(billing))
				return "", false
			}
		}
	}
}

func (s *seatStream) finishSeat(
	ctx context.Context,
	reply conversation.Message,
	firstTextAt *time.Time,
	charged int,
	sink EventSink,
) bool {
	if firstTextAt == nil {
		s.cutSeat(ctx, reply, nil, charged, sink, true)
		return false
	}
	if err := s.repository.FinalizeMessage(ctx, reply.ID, conversation.MessageDone); err != nil {
		s.cutSeat(ctx, reply, firstTextAt, charged, sink, true)
		return false
	}
	if err := sink.SeatDone(reply.ID, conversation.MessageDone, firstTextAt); err != nil {
		s.pause(ctx, reply.RoundID, charged)
		return false
	}
	return true
}

// haltSeat 在首字时余额不足：该位定稿中断、余下座位不再生成，本轮直接结清为 halted。
func (s *seatStream) haltSeat(
	ctx context.Context,
	billing *billingState,
	stopped conversation.Message,
	remaining []conversation.Message,
	sink EventSink,
) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = s.repository.FinalizeMessage(writeCtx, stopped.ID, conversation.MessageCut)
	for _, reply := range remaining {
		_ = s.repository.FinalizeMessage(writeCtx, reply.ID, conversation.MessageCut)
	}
	at := s.clock.Now()
	_ = s.repository.SettleRound(writeCtx, stopped.RoundID, conversation.RoundHalted, billing.charged, at)
	if err := sink.SeatDone(stopped.ID, conversation.MessageCut, nil); err != nil {
		return
	}
	_ = sink.RoundSettled(
		stopped.RoundID, conversation.RoundHalted, billing.charged, s.settleBalance(writeCtx, billing),
	)
}

func (s *seatStream) cutSeat(
	ctx context.Context,
	reply conversation.Message,
	firstTextAt *time.Time,
	charged int,
	sink EventSink,
	notify bool,
) bool {
	s.abort(ctx, []conversation.Message{reply}, reply.RoundID, charged)
	if err := sink.SeatDone(reply.ID, conversation.MessageCut, firstTextAt); err != nil {
		return false
	}
	if notify {
		s.fail(sink, "UPSTREAM_FAILED", "这一轮没接住，已写的内容都留着。")
	}
	return false
}

func (s *seatStream) fail(sink EventSink, code, message string) {
	_ = sink.Failure(code, message)
}

// abort 在客户端已断开或事件发不出去时，把本轮占位定稿为中断并暂停。
func (s *seatStream) abort(ctx context.Context, replies []conversation.Message, roundID string, charged int) {
	s.endEarly(ctx, replies)
	if roundID != "" {
		s.pause(ctx, roundID, charged)
	}
}

// pause 把一轮停在暂停态并记下已计费条数，等待后续选择。
func (s *seatStream) pause(ctx context.Context, roundID string, charged int) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = s.repository.PauseRound(writeCtx, roundID, charged, s.clock.Now())
}

// endEarly 在请求上下文已取消时也能完成定稿，因此换一个不受取消影响的上下文。
func (s *seatStream) endEarly(ctx context.Context, replies []conversation.Message) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	for _, reply := range replies {
		_ = s.repository.FinalizeMessage(writeCtx, reply.ID, conversation.MessageCut)
	}
}
