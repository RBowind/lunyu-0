package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	app "lunyu/internal/app/conversation"
)

// ConversationSageDirectory 从 sages 表读取生成应答所需的在线档案。
type ConversationSageDirectory struct {
	pool *pgxpool.Pool
}

// NewConversationSageDirectory 装配智者档案读取。
func NewConversationSageDirectory(pool *pgxpool.Pool) *ConversationSageDirectory {
	return &ConversationSageDirectory{pool: pool}
}

// OnlineSage 返回在线智者；不存在或已下架返回 ErrSageOffline。
func (r *ConversationSageDirectory) OnlineSage(ctx context.Context, id int) (app.SageProfile, error) {
	var profile app.SageProfile
	err := r.pool.QueryRow(ctx,
		"select id, name, title, welcome, persona_prompt from sages where id = $1 and status = 'online'",
		id,
	).Scan(&profile.ID, &profile.Name, &profile.Title, &profile.Welcome, &profile.Persona)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.SageProfile{}, app.ErrSageOffline
	}
	if err != nil {
		return app.SageProfile{}, fmt.Errorf("load online sage: %w", err)
	}
	return profile, nil
}
