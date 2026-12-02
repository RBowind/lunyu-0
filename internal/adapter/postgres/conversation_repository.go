package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

// ConversationRepository 读写会话、轮次与消息。
type ConversationRepository struct {
	pool *pgxpool.Pool
}

// NewConversationRepository 装配会话仓储。
func NewConversationRepository(pool *pgxpool.Pool) *ConversationRepository {
	return &ConversationRepository{pool: pool}
}

const conversationColumns = "id, kind, owner_type, owner_key, sage_id, seats, created_at, last_activity_at"

// FindLatestSingle 返回归属方与某位智者之间最近活跃的私聊。
func (r *ConversationRepository) FindLatestSingle(ctx context.Context, owner conversation.Owner, sageID int) (conversation.Conversation, bool, error) {
	row := r.pool.QueryRow(ctx,
		"select "+conversationColumns+" from conversations "+
			"where owner_type = $1 and owner_key = $2 and sage_id = $3 and kind = 'single' "+
			"order by last_activity_at desc, created_at desc limit 1",
		string(owner.Type), owner.Key, sageID,
	)
	item, err := scanConversation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return conversation.Conversation{}, false, nil
	}
	if err != nil {
		return conversation.Conversation{}, false, fmt.Errorf("find latest single conversation: %w", err)
	}
	return item, true, nil
}

// CreateConversation 写入一条会话。
func (r *ConversationRepository) CreateConversation(ctx context.Context, item conversation.Conversation) error {
	_, err := r.pool.Exec(ctx,
		"insert into conversations ("+conversationColumns+") values ($1,$2,$3,$4,$5,$6,$7,$8)",
		item.ID, string(item.Kind), string(item.OwnerType), item.OwnerKey, item.SageID, item.Seats,
		item.CreatedAt, item.LastActivityAt,
	)
	if err != nil {
		return fmt.Errorf("insert conversation: %w", err)
	}
	return nil
}

// GetConversation 按标识读取会话。
func (r *ConversationRepository) GetConversation(ctx context.Context, id string) (conversation.Conversation, bool, error) {
	row := r.pool.QueryRow(ctx, "select "+conversationColumns+" from conversations where id = $1", id)
	item, err := scanConversation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return conversation.Conversation{}, false, nil
	}
	if err != nil {
		return conversation.Conversation{}, false, fmt.Errorf("get conversation: %w", err)
	}
	return item, true, nil
}

const roundColumns = "id, conversation_id, seq, request_id, trigger, mention_sage_id, user_input, status, charged_count, created_at, updated_at, settled_at"

// LatestRound 返回会话里最近的一轮；还没有轮时 found 为 false。
func (r *ConversationRepository) LatestRound(ctx context.Context, conversationID string) (conversation.Round, bool, error) {
	row := r.pool.QueryRow(ctx,
		"select "+roundColumns+" from rounds where conversation_id = $1 order by seq desc limit 1",
		conversationID,
	)
	item, err := scanRound(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return conversation.Round{}, false, nil
	}
	if err != nil {
		return conversation.Round{}, false, fmt.Errorf("latest round: %w", err)
	}
	return item, true, nil
}

// FindRoundByRequestID 按请求标识取轮，用于去重。
func (r *ConversationRepository) FindRoundByRequestID(ctx context.Context, conversationID, requestID string) (conversation.Round, bool, error) {
	row := r.pool.QueryRow(ctx,
		"select "+roundColumns+" from rounds where conversation_id = $1 and request_id = $2",
		conversationID, requestID,
	)
	item, err := scanRound(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return conversation.Round{}, false, nil
	}
	if err != nil {
		return conversation.Round{}, false, fmt.Errorf("find round by request: %w", err)
	}
	return item, true, nil
}

// GetRound 按标识读取一轮。
func (r *ConversationRepository) GetRound(ctx context.Context, roundID string) (conversation.Round, bool, error) {
	row := r.pool.QueryRow(ctx, "select "+roundColumns+" from rounds where id = $1", roundID)
	item, err := scanRound(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return conversation.Round{}, false, nil
	}
	if err != nil {
		return conversation.Round{}, false, fmt.Errorf("get round: %w", err)
	}
	return item, true, nil
}

// GetMessage 按标识读取一条消息。
func (r *ConversationRepository) GetMessage(ctx context.Context, messageID string) (conversation.Message, bool, error) {
	row := r.pool.QueryRow(ctx, "select "+messageColumns+" from messages where id = $1", messageID)
	item, err := scanMessage(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return conversation.Message{}, false, nil
	}
	if err != nil {
		return conversation.Message{}, false, fmt.Errorf("get message: %w", err)
	}
	return item, true, nil
}

// ListRoundMessages 按座位与序号读取一轮里的全部消息。
func (r *ConversationRepository) ListRoundMessages(ctx context.Context, roundID string) ([]conversation.Message, error) {
	rows, err := r.pool.Query(ctx,
		"select "+messageColumns+" from messages where round_id = $1 order by seq", roundID,
	)
	if err != nil {
		return nil, fmt.Errorf("list round messages: %w", err)
	}
	defer rows.Close()

	items := make([]conversation.Message, 0, conversation.MaxSeats+1)
	for rows.Next() {
		item, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("scan round message: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate round messages: %w", err)
	}
	return items, nil
}

// HasGeneratingRound 报告会话里是否已有生成中的轮。
func (r *ConversationRepository) HasGeneratingRound(ctx context.Context, conversationID string) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx,
		"select exists (select 1 from rounds where conversation_id = $1 and status = 'generating')",
		conversationID,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check generating round: %w", err)
	}
	return exists, nil
}

// CreateRound 在同一事务里写入本轮、使用者消息与应答占位行，并回填会话内序号。
// claim 非空时游客次数的判定与扣减也写在这条事务里，建轮失败不会白扣次数。
func (r *ConversationRepository) CreateRound(ctx context.Context, round conversation.Round, user, reply conversation.Message, claim *app.GuestQuotaClaim) (conversation.Round, conversation.Message, conversation.Message, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, fmt.Errorf("begin round: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if err := tx.QueryRow(ctx,
		"select coalesce(max(seq), 0) + 1 from rounds where conversation_id = $1", round.ConversationID,
	).Scan(&round.Seq); err != nil {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, fmt.Errorf("next round seq: %w", err)
	}
	if _, err := tx.Exec(ctx,
		"insert into rounds ("+roundColumns+") values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)",
		round.ID, round.ConversationID, round.Seq, round.RequestID, string(round.Trigger), round.MentionSageID,
		round.UserInput, string(round.Status), round.ChargedCount, round.CreatedAt, round.UpdatedAt, round.SettledAt,
	); err != nil {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, conflictOrWrap("insert round", err)
	}
	if err := consumeGuestQuota(ctx, tx, claim); err != nil {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, err
	}

	if err := tx.QueryRow(ctx,
		"select coalesce(max(seq), 0) + 1 from messages where conversation_id = $1", round.ConversationID,
	).Scan(&user.Seq); err != nil {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, fmt.Errorf("next message seq: %w", err)
	}
	reply.Seq = user.Seq + 1
	for _, message := range []*conversation.Message{&user, &reply} {
		if _, err := tx.Exec(ctx,
			"insert into messages (id, conversation_id, round_id, seq, role, sage_id, seat_order, content, status, first_text_at, created_at) "+
				"values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)",
			message.ID, message.ConversationID, message.RoundID, message.Seq, string(message.Role),
			message.SageID, message.SeatOrder, message.Content, string(message.Status), message.FirstTextAt, message.CreatedAt,
		); err != nil {
			return conversation.Round{}, conversation.Message{}, conversation.Message{}, conflictOrWrap("insert message", err)
		}
	}

	if _, err := tx.Exec(ctx,
		"update conversations set last_activity_at = $2 where id = $1",
		round.ConversationID, round.CreatedAt,
	); err != nil {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, fmt.Errorf("touch conversation: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, conflictOrWrap("commit round", err)
	}
	return round, user, reply, nil
}

// CreateGroupRound 在同一事务里定下阵容、写入本轮、使用者消息与每位一行的应答占位。
// claim 非空时游客次数的判定与扣减也写在这条事务里，建轮失败不会白扣次数。
func (r *ConversationRepository) CreateGroupRound(ctx context.Context, round conversation.Round, user conversation.Message, replies []conversation.Message, seats []int, claim *app.GuestQuotaClaim) (conversation.Round, conversation.Message, []conversation.Message, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return conversation.Round{}, conversation.Message{}, nil, fmt.Errorf("begin group round: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if _, err := tx.Exec(ctx,
		"update conversations set seats = $2, last_activity_at = $3 where id = $1",
		round.ConversationID, seats, round.CreatedAt,
	); err != nil {
		return conversation.Round{}, conversation.Message{}, nil, fmt.Errorf("set conversation seats: %w", err)
	}

	if err := tx.QueryRow(ctx,
		"select coalesce(max(seq), 0) + 1 from rounds where conversation_id = $1", round.ConversationID,
	).Scan(&round.Seq); err != nil {
		return conversation.Round{}, conversation.Message{}, nil, fmt.Errorf("next round seq: %w", err)
	}
	if _, err := tx.Exec(ctx,
		"insert into rounds ("+roundColumns+") values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)",
		round.ID, round.ConversationID, round.Seq, round.RequestID, string(round.Trigger), round.MentionSageID,
		round.UserInput, string(round.Status), round.ChargedCount, round.CreatedAt, round.UpdatedAt, round.SettledAt,
	); err != nil {
		return conversation.Round{}, conversation.Message{}, nil, conflictOrWrap("insert round", err)
	}
	if err := consumeGuestQuota(ctx, tx, claim); err != nil {
		return conversation.Round{}, conversation.Message{}, nil, err
	}

	if err := tx.QueryRow(ctx,
		"select coalesce(max(seq), 0) + 1 from messages where conversation_id = $1", round.ConversationID,
	).Scan(&user.Seq); err != nil {
		return conversation.Round{}, conversation.Message{}, nil, fmt.Errorf("next message seq: %w", err)
	}
	next := user.Seq
	for index := range replies {
		next++
		replies[index].Seq = next
	}
	all := make([]*conversation.Message, 0, len(replies)+1)
	all = append(all, &user)
	for index := range replies {
		all = append(all, &replies[index])
	}
	for _, message := range all {
		if _, err := tx.Exec(ctx,
			"insert into messages (id, conversation_id, round_id, seq, role, sage_id, seat_order, content, status, first_text_at, created_at) "+
				"values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)",
			message.ID, message.ConversationID, message.RoundID, message.Seq, string(message.Role),
			message.SageID, message.SeatOrder, message.Content, string(message.Status), message.FirstTextAt, message.CreatedAt,
		); err != nil {
			return conversation.Round{}, conversation.Message{}, nil, conflictOrWrap("insert message", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return conversation.Round{}, conversation.Message{}, nil, conflictOrWrap("commit group round", err)
	}
	return round, user, replies, nil
}

// ResumeRound 把暂停的轮置回生成中、该位应答置回正在说；首字时间保持不变。
func (r *ConversationRepository) ResumeRound(ctx context.Context, roundID, messageID string, at time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin resume round: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	result, err := tx.Exec(ctx,
		"update rounds set status = 'generating', updated_at = $2 where id = $1 and status = 'paused'", roundID, at,
	)
	if err != nil {
		return fmt.Errorf("resume round: %w", err)
	}
	if result.RowsAffected() == 0 {
		return app.ErrRoundNotPaused
	}
	if _, err := tx.Exec(ctx,
		"update messages set status = 'speaking' where id = $1", messageID,
	); err != nil {
		return fmt.Errorf("resume message: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit resume round: %w", err)
	}
	return nil
}

// ReopenRound 把暂停的轮置回生成中，不改动任何应答；「让下一位接着」用它占住本轮。
func (r *ConversationRepository) ReopenRound(ctx context.Context, roundID string, at time.Time) error {
	result, err := r.pool.Exec(ctx,
		"update rounds set status = 'generating', updated_at = $2 where id = $1 and status = 'paused'",
		roundID, at,
	)
	if err != nil {
		return fmt.Errorf("reopen round: %w", err)
	}
	if result.RowsAffected() == 0 {
		return app.ErrRoundNotPaused
	}
	return nil
}

// MarkMessageSpeaking 记录首字到达时刻，作为计费依据。
func (r *ConversationRepository) MarkMessageSpeaking(ctx context.Context, messageID string, at time.Time) error {
	_, err := r.pool.Exec(ctx,
		"update messages set status = 'speaking', first_text_at = $2 where id = $1", messageID, at,
	)
	if err != nil {
		return fmt.Errorf("mark message speaking: %w", err)
	}
	return nil
}

// AppendMessageText 把上游分片追加到应答正文。
func (r *ConversationRepository) AppendMessageText(ctx context.Context, messageID, text string) error {
	_, err := r.pool.Exec(ctx,
		"update messages set content = content || $2 where id = $1", messageID, text,
	)
	if err != nil {
		return fmt.Errorf("append message text: %w", err)
	}
	return nil
}

// FinalizeMessage 定稿一条消息。
func (r *ConversationRepository) FinalizeMessage(ctx context.Context, messageID string, status conversation.MessageStatus) error {
	_, err := r.pool.Exec(ctx, "update messages set status = $2 where id = $1", messageID, string(status))
	if err != nil {
		return fmt.Errorf("finalize message: %w", err)
	}
	return nil
}

// SettleRound 结清一轮，charged_count 按该轮计费流水条数回填，不信任内存计数。
// 只接受生成中或暂停中的轮：暂停轮的单聊「就这样吧」直接结清。状态已迁移过时返回 ErrRoundStateConflict。
func (r *ConversationRepository) SettleRound(ctx context.Context, roundID string, status conversation.RoundStatus, _ int, at time.Time) error {
	result, err := r.pool.Exec(ctx,
		"update rounds set status = $2, settled_at = $3, updated_at = $3, "+
			"charged_count = (select count(*) from ledger_entries "+
			"where kind = 'charge' and ref_type = 'round' and ref_id = rounds.id::text) "+
			"where id = $1 and status in ('generating', 'paused')",
		roundID, string(status), at,
	)
	if err != nil {
		return fmt.Errorf("settle round: %w", err)
	}
	if result.RowsAffected() == 0 {
		return app.ErrRoundStateConflict
	}
	return nil
}

// PauseRound 把生成中的一轮停在暂停态并记下已经计费的条数，等待使用者选择。
// 状态已迁移过时返回 ErrRoundStateConflict，迟到的收尾写不回暂停态。
func (r *ConversationRepository) PauseRound(ctx context.Context, roundID string, chargedCount int, at time.Time) error {
	result, err := r.pool.Exec(ctx,
		"update rounds set status = 'paused', charged_count = $2, updated_at = $3 "+
			"where id = $1 and status = 'generating'",
		roundID, chargedCount, at,
	)
	if err != nil {
		return fmt.Errorf("pause round: %w", err)
	}
	if result.RowsAffected() == 0 {
		return app.ErrRoundStateConflict
	}
	return nil
}

// ReclaimStaleRounds 把会话里暂停的轮与超时仍在生成中的轮一并提前终止，已写正文保留；
// 没轮到与正在写的应答定稿为中断。残留判定取 updated_at：生成期间的定时刷新让它区分在途与残留。
func (r *ConversationRepository) ReclaimStaleRounds(ctx context.Context, conversationID string, staleBefore, at time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin reclaim rounds: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	const stale = "conversation_id = $1 and (status = 'paused' or (status = 'generating' and updated_at < $2))"
	if _, err := tx.Exec(ctx,
		"update messages set status = 'cut' where status in ('thinking', 'speaking') and round_id in ("+
			"select id from rounds where "+stale+")",
		conversationID, staleBefore,
	); err != nil {
		return fmt.Errorf("cut unfinished messages: %w", err)
	}
	if _, err := tx.Exec(ctx,
		"update rounds set status = 'halted', settled_at = $3, updated_at = $3 where "+stale,
		conversationID, staleBefore, at,
	); err != nil {
		return fmt.Errorf("reclaim rounds: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit reclaim rounds: %w", err)
	}
	return nil
}

// TouchRound 刷新生成中的轮的 updated_at，供残留判定使用；已不在生成中时不做任何事。
func (r *ConversationRepository) TouchRound(ctx context.Context, roundID string, at time.Time) error {
	if _, err := r.pool.Exec(ctx,
		"update rounds set updated_at = $2 where id = $1 and status = 'generating'", roundID, at,
	); err != nil {
		return fmt.Errorf("touch round: %w", err)
	}
	return nil
}

const messageColumns = "id, conversation_id, round_id, seq, role, sage_id, seat_order, content, status, first_text_at, created_at"

// ListMessages 按序号倒序读取一页消息；before 为排他游标。
func (r *ConversationRepository) ListMessages(ctx context.Context, conversationID string, before *int, limit int) ([]conversation.Message, error) {
	rows, err := r.pool.Query(ctx,
		"select "+messageColumns+" from messages "+
			"where conversation_id = $1 and ($2::int is null or seq < $2) "+
			"order by seq desc limit $3",
		conversationID, before, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	defer rows.Close()

	items := make([]conversation.Message, 0, limit)
	for rows.Next() {
		item, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate messages: %w", err)
	}
	return items, nil
}

func scanConversation(row pgx.Row) (conversation.Conversation, error) {
	var (
		item      conversation.Conversation
		kind      string
		ownerType string
	)
	err := row.Scan(&item.ID, &kind, &ownerType, &item.OwnerKey, &item.SageID, &item.Seats, &item.CreatedAt, &item.LastActivityAt)
	item.Kind = conversation.Kind(kind)
	item.OwnerType = conversation.OwnerType(ownerType)
	return item, err
}

func scanRound(row pgx.Row) (conversation.Round, error) {
	var (
		item    conversation.Round
		trigger string
		status  string
	)
	err := row.Scan(&item.ID, &item.ConversationID, &item.Seq, &item.RequestID, &trigger, &item.MentionSageID,
		&item.UserInput, &status, &item.ChargedCount, &item.CreatedAt, &item.UpdatedAt, &item.SettledAt)
	item.Trigger = conversation.Trigger(trigger)
	item.Status = conversation.RoundStatus(status)
	return item, err
}

func scanMessage(row pgx.Row) (conversation.Message, error) {
	var (
		item   conversation.Message
		role   string
		status string
	)
	err := row.Scan(&item.ID, &item.ConversationID, &item.RoundID, &item.Seq, &role, &item.SageID,
		&item.SeatOrder, &item.Content, &status, &item.FirstTextAt, &item.CreatedAt)
	item.Role = conversation.Role(role)
	item.Status = conversation.MessageStatus(status)
	return item, err
}

func conflictOrWrap(action string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return app.ErrRoundInProgress
	}
	return fmt.Errorf("%s: %w", action, err)
}
