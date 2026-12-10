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
		"select id, name, title, welcome, persona_prompt, thoughts, sea_group, character_type, sort_order "+
			"from sages where id = $1 and status = 'online'",
		id,
	).Scan(
		&profile.ID, &profile.Name, &profile.Title, &profile.Welcome, &profile.Persona, &profile.Thoughts,
		&profile.SeaGroup, &profile.CharacterType, &profile.SortOrder,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.SageProfile{}, app.ErrSageOffline
	}
	if err != nil {
		return app.SageProfile{}, fmt.Errorf("load online sage: %w", err)
	}
	return profile, nil
}

// OnlineSages 返回全部在线智者的档案，按目录顺序排列，供按话题选人使用。
func (r *ConversationSageDirectory) OnlineSages(ctx context.Context) ([]app.SageProfile, error) {
	rows, err := r.pool.Query(ctx,
		"select id, name, title, welcome, persona_prompt, thoughts, sea_group, character_type, sort_order from sages "+
			"where status = 'online' order by sort_order, id",
	)
	if err != nil {
		return nil, fmt.Errorf("list online sages: %w", err)
	}
	defer rows.Close()

	profiles := make([]app.SageProfile, 0, 54)
	for rows.Next() {
		var profile app.SageProfile
		if err := rows.Scan(
			&profile.ID, &profile.Name, &profile.Title, &profile.Welcome, &profile.Persona, &profile.Thoughts,
			&profile.SeaGroup, &profile.CharacterType, &profile.SortOrder,
		); err != nil {
			return nil, fmt.Errorf("scan online sage: %w", err)
		}
		profiles = append(profiles, profile)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate online sages: %w", err)
	}
	return profiles, nil
}
