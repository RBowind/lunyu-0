package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	conversationapp "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

var errUnauthenticated = errors.New("unauthenticated")

type openConversationRequest struct {
	Kind   string `json:"kind"`
	SageID *int   `json:"sageId"`
}

type openConversationResponse struct {
	ConversationID string `json:"conversationId"`
	Kind           string `json:"kind"`
	Seats          []int  `json:"seats"`
	Created        bool   `json:"created"`
}

type startRoundRequest struct {
	RequestID     string `json:"requestId"`
	Input         string `json:"input"`
	Trigger       string `json:"trigger"`
	MentionSageID *int   `json:"mentionSageId"`
}

type continueRoundRequest struct {
	Action    string `json:"action"`
	MessageID string `json:"messageId"`
}

type messageDTO struct {
	ID      string `json:"id"`
	Seq     int    `json:"seq"`
	Role    string `json:"role"`
	SageID  *int   `json:"sageId"`
	Content string `json:"content"`
	Status  string `json:"status"`
}

type messagesResponse struct {
	Items      []messageDTO `json:"items"`
	NextBefore *int         `json:"nextBefore"`
	HasMore    bool         `json:"hasMore"`
}

func (s *Server) openConversation(w http.ResponseWriter, r *http.Request) {
	owner, err := s.ownerFromRequest(r)
	if err != nil {
		s.writeConversationError(w, r, err)
		return
	}
	var body openConversationRequest
	if err := decodeJSON(w, r, &body); err != nil {
		s.writeConversationError(w, r, conversationapp.ErrInvalidInput)
		return
	}
	kind := conversation.Kind(body.Kind)
	if kind != conversation.KindSingle && kind != conversation.KindGroup {
		s.writeConversationError(w, r, conversationapp.ErrInvalidInput)
		return
	}

	result, err := s.conversations.Open.Execute(r.Context(), owner, kind, body.SageID)
	if err != nil {
		s.writeConversationError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, openConversationResponse{
		ConversationID: result.Conversation.ID,
		Kind:           string(result.Conversation.Kind),
		Seats:          result.Conversation.Seats,
		Created:        result.Created,
	})
}

func (s *Server) listMessages(w http.ResponseWriter, r *http.Request) {
	owner, err := s.ownerFromRequest(r)
	if err != nil {
		s.writeConversationError(w, r, err)
		return
	}
	conversationID := r.PathValue("id")
	if conversationID == "" {
		s.writeConversationError(w, r, conversationapp.ErrConversationNotFound)
		return
	}
	before, err := positiveIntQuery(r, "before")
	if err != nil {
		s.writeConversationError(w, r, conversationapp.ErrInvalidInput)
		return
	}
	limit, err := positiveIntQuery(r, "limit")
	if err != nil {
		s.writeConversationError(w, r, conversationapp.ErrInvalidInput)
		return
	}
	limitValue := 0
	if limit != nil {
		limitValue = *limit
	}

	page, err := s.conversations.Messages.Execute(r.Context(), conversationapp.ListMessagesInput{
		Owner:          owner,
		ConversationID: conversationID,
		Before:         before,
		Limit:          limitValue,
	})
	if err != nil {
		s.writeConversationError(w, r, err)
		return
	}

	items := make([]messageDTO, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, messageDTO{
			ID: item.ID, Seq: item.Seq, Role: string(item.Role),
			SageID: item.SageID, Content: item.Content, Status: string(item.Status),
		})
	}
	writeJSON(w, http.StatusOK, messagesResponse{
		Items: items, NextBefore: page.NextBefore, HasMore: page.HasMore,
	})
}

func (s *Server) startRound(w http.ResponseWriter, r *http.Request) {
	owner, err := s.ownerFromRequest(r)
	if err != nil {
		s.writeConversationError(w, r, err)
		return
	}
	conversationID := r.PathValue("id")
	if conversationID == "" {
		s.writeConversationError(w, r, conversationapp.ErrConversationNotFound)
		return
	}
	var body startRoundRequest
	if err := decodeJSON(w, r, &body); err != nil {
		s.writeConversationError(w, r, conversationapp.ErrInvalidInput)
		return
	}
	trigger := conversation.Trigger(body.Trigger)
	if trigger == "" {
		trigger = conversation.TriggerQuestion
	}

	input := conversationapp.StartRoundInput{
		Owner:          owner,
		ConversationID: conversationID,
		RequestID:      body.RequestID,
		Input:          body.Input,
		Trigger:        trigger,
		MentionSageID:  body.MentionSageID,
	}
	if owner.Type == conversation.OwnerGuest {
		ip, err := clientIP(r)
		if err != nil {
			s.writeConversationError(w, r, conversationapp.ErrInvalidInput)
			return
		}
		input.GuestIP = ip
	}

	sink := newSSESink(w)
	err = s.conversations.Rounds.Execute(r.Context(), input, sink)
	if err == nil {
		return
	}
	if !sink.started {
		s.writeConversationError(w, r, err)
		return
	}
	s.logger.WarnContext(r.Context(), "round stream ended with error",
		"request_id", requestIDFrom(r.Context()),
		"error", err,
	)
}

func (s *Server) continueRound(w http.ResponseWriter, r *http.Request) {
	owner, err := s.ownerFromRequest(r)
	if err != nil {
		s.writeConversationError(w, r, err)
		return
	}
	roundID := r.PathValue("id")
	if roundID == "" {
		s.writeConversationError(w, r, conversationapp.ErrRoundNotPaused)
		return
	}
	var body continueRoundRequest
	if err := decodeJSON(w, r, &body); err != nil {
		s.writeConversationError(w, r, conversationapp.ErrInvalidInput)
		return
	}

	sink := newSSESink(w)
	err = s.conversations.Continue.Execute(r.Context(), conversationapp.ContinueRoundInput{
		Owner:     owner,
		RoundID:   roundID,
		Action:    conversationapp.ContinueAction(body.Action),
		MessageID: body.MessageID,
	}, sink)
	if err == nil {
		return
	}
	if !sink.started {
		s.writeConversationError(w, r, err)
		return
	}
	s.logger.WarnContext(r.Context(), "continue stream ended with error",
		"request_id", requestIDFrom(r.Context()),
		"error", err,
	)
}

func (s *Server) ownerFromRequest(r *http.Request) (conversation.Owner, error) {
	authorization := strings.TrimSpace(r.Header.Get("Authorization"))
	if authorization != "" {
		credential, ok := strings.CutPrefix(authorization, "Bearer ")
		if !ok {
			return conversation.Owner{}, errUnauthenticated
		}
		accountRef, ok := strings.CutPrefix(strings.TrimSpace(credential), "dev:")
		if !ok || accountRef == "" || !s.devAuth {
			return conversation.Owner{}, errUnauthenticated
		}
		return conversation.Owner{Type: conversation.OwnerAccount, Key: accountRef}, nil
	}
	guestID := strings.TrimSpace(r.Header.Get("X-Guest-Id"))
	if guestID == "" || len(guestID) > 128 {
		return conversation.Owner{}, errUnauthenticated
	}
	return conversation.Owner{Type: conversation.OwnerGuest, Key: guestID}, nil
}

// clientIP 取网关注入的出口地址：X-Forwarded-For 第一段、X-Real-IP，最后回退连接地址。
// 客户端自报的头在这里只当网关透传结果读，不单独采信。
func clientIP(r *http.Request) (netip.Addr, error) {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		first, _, _ := strings.Cut(forwarded, ",")
		if ip, err := parseIP(first); err == nil {
			return ip, nil
		}
	}
	if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
		if ip, err := parseIP(realIP); err == nil {
			return ip, nil
		}
	}
	return parseIP(r.RemoteAddr)
}

func parseIP(raw string) (netip.Addr, error) {
	raw = strings.TrimSpace(raw)
	if host, _, err := net.SplitHostPort(raw); err == nil {
		raw = host
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return netip.Addr{}, err
	}
	return addr.Unmap(), nil
}

func positiveIntQuery(r *http.Request, name string) (*int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return nil, fmt.Errorf("%s must be a positive integer", name)
	}
	return &value, nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	return json.NewDecoder(r.Body).Decode(target)
}

func (s *Server) writeConversationError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	body := errorResponse{Code: "INTERNAL_ERROR", Message: "服务暂时不可用，请稍后重试"}
	switch {
	case errors.Is(err, errUnauthenticated):
		status = http.StatusUnauthorized
		body = errorResponse{Code: "UNAUTHENTICATED", Message: "请先登录或带上游客标识"}
	case errors.Is(err, conversationapp.ErrSageOffline):
		status = http.StatusNotFound
		body = errorResponse{Code: "SAGE_OFFLINE", Message: "这位智者暂时不在"}
	case errors.Is(err, conversationapp.ErrConversationNotFound):
		status = http.StatusNotFound
		body = errorResponse{Code: "CONVERSATION_NOT_FOUND", Message: "会话不存在"}
	case errors.Is(err, conversationapp.ErrGuestExhausted):
		status = http.StatusTooManyRequests
		body = errorResponse{Code: "GUEST_EXHAUSTED", Message: "免费体验用完了"}
	case errors.Is(err, conversationapp.ErrRoundInProgress):
		status = http.StatusConflict
		body = errorResponse{Code: "ROUND_IN_PROGRESS", Message: "这一轮还在生成"}
	case errors.Is(err, conversationapp.ErrProfileIncomplete):
		status = http.StatusForbidden
		body = errorResponse{Code: "PROFILE_INCOMPLETE", Message: "先补上昵称与头像标记"}
	case errors.Is(err, conversationapp.ErrQuotaInsufficient):
		status = http.StatusConflict
		body = errorResponse{Code: "QUOTA_INSUFFICIENT", Message: "鱼元余额不足"}
	case errors.Is(err, conversationapp.ErrMatchEmpty):
		status = http.StatusUnprocessableEntity
		body = errorResponse{Code: "MATCH_EMPTY", Message: "这一批没有可论见的智者"}
	case errors.Is(err, conversationapp.ErrMentionNotInSeats):
		status = http.StatusBadRequest
		body = errorResponse{Code: "INVALID_INPUT", Message: "被点者不在这一轮的阵容里"}
	case errors.Is(err, conversationapp.ErrInvalidInput):
		status = http.StatusBadRequest
		body = errorResponse{Code: "INVALID_INPUT", Message: "请求缺少必要字段"}
	case errors.Is(err, conversationapp.ErrRoundNotPaused):
		status = http.StatusConflict
		body = errorResponse{Code: "ROUND_NOT_PAUSED", Message: "这一轮不在暂停状态"}
	case errors.Is(err, conversationapp.ErrMessageNotFound):
		status = http.StatusNotFound
		body = errorResponse{Code: "MESSAGE_NOT_FOUND", Message: "这条应答不属于本轮"}
	case errors.Is(err, conversationapp.ErrRoundStateConflict):
		status = http.StatusConflict
		body = errorResponse{Code: "ROUND_STATE_CONFLICT", Message: "这一轮状态已经变了"}
	case errors.Is(err, conversationapp.ErrUnsupportedTrigger),
		errors.Is(err, conversationapp.ErrUnsupportedKind):
		status = http.StatusBadRequest
		body = errorResponse{Code: "UNSUPPORTED_REQUEST", Message: "这一种发起方式还没开"}
	default:
		s.logger.ErrorContext(r.Context(), "conversation request failed",
			"request_id", requestIDFrom(r.Context()),
			"error", err,
		)
	}
	writeJSON(w, status, body)
}

type sseSink struct {
	writer  http.ResponseWriter
	control *http.ResponseController
	started bool
}

func newSSESink(w http.ResponseWriter) *sseSink {
	return &sseSink{writer: w, control: http.NewResponseController(w)}
}

func (s *sseSink) Ack(roundID string, seq int, userMessageID string) error {
	return s.send("ack", ackPayload{RoundID: roundID, Seq: seq, UserMessageID: userMessageID})
}

func (s *sseSink) Seats(assignments []conversationapp.SeatAssignment) error {
	seats := make([]seatPayload, 0, len(assignments))
	for _, item := range assignments {
		seats = append(seats, seatPayload{Seat: item.Seat, SageID: item.SageID})
	}
	return s.send("seats", seatsPayload{Seats: seats})
}

func (s *sseSink) SeatStart(messageID string, seat, sageID int) error {
	return s.send("seat_start", seatStartPayload{MessageID: messageID, Seat: seat, SageID: sageID})
}

func (s *sseSink) Delta(messageID, text string) error {
	return s.send("delta", deltaPayload{MessageID: messageID, Text: text})
}

func (s *sseSink) SeatDone(messageID string, status conversation.MessageStatus, firstTextAt *time.Time) error {
	var first *string
	if firstTextAt != nil {
		formatted := firstTextAt.UTC().Format(time.RFC3339Nano)
		first = &formatted
	}
	return s.send("seat_done", seatDonePayload{
		MessageID: messageID, Status: string(status), FirstTextAt: first,
	})
}

func (s *sseSink) RoundPaused(roundID, messageID string) error {
	return s.send("round_paused", roundPausedPayload{RoundID: roundID, MessageID: messageID})
}

func (s *sseSink) RoundSettled(
	roundID string,
	status conversation.RoundStatus,
	chargedCount int,
	balanceFish *int64,
) error {
	return s.send("round_settled", roundSettledPayload{
		RoundID: roundID, Status: string(status), BalanceFish: balanceFish, ChargedCount: chargedCount,
	})
}

func (s *sseSink) Failure(code, message string) error {
	return s.send("error", errorPayload{Code: code, Message: message})
}

func (s *sseSink) send(name string, payload any) error {
	if err := s.begin(); err != nil {
		return err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode %s event: %w", name, err)
	}
	if _, err := fmt.Fprintf(s.writer, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return err
	}
	return s.control.Flush()
}

func (s *sseSink) begin() error {
	if s.started {
		return nil
	}
	header := s.writer.Header()
	header.Set("Content-Type", "text/event-stream; charset=utf-8")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
	s.writer.WriteHeader(http.StatusOK)
	s.started = true
	return s.control.Flush()
}

type ackPayload struct {
	RoundID       string `json:"roundId"`
	Seq           int    `json:"seq"`
	UserMessageID string `json:"userMessageId"`
}

type seatPayload struct {
	Seat   int `json:"seat"`
	SageID int `json:"sageId"`
}

type seatsPayload struct {
	Seats []seatPayload `json:"seats"`
}

type seatStartPayload struct {
	MessageID string `json:"messageId"`
	Seat      int    `json:"seat"`
	SageID    int    `json:"sageId"`
}

type deltaPayload struct {
	MessageID string `json:"messageId"`
	Text      string `json:"text"`
}

type seatDonePayload struct {
	MessageID   string  `json:"messageId"`
	Status      string  `json:"status"`
	FirstTextAt *string `json:"firstTextAt"`
}

type roundPausedPayload struct {
	RoundID   string `json:"roundId"`
	MessageID string `json:"messageId"`
}

type roundSettledPayload struct {
	RoundID      string `json:"roundId"`
	Status       string `json:"status"`
	BalanceFish  *int64 `json:"balanceFish"`
	ChargedCount int    `json:"chargedCount"`
}

type errorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
