// Package postgres 实现智者档案的事实存储。
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"lunyu/internal/domain/catalog"
)

// SageRepository 从 sages 表读取上架档案。
type SageRepository struct {
	pool *pgxpool.Pool
}

// NewSageRepository 装配仓储。
func NewSageRepository(pool *pgxpool.Pool) *SageRepository {
	return &SageRepository{pool: pool}
}

const listOnlineQuery = `select id, name, title, thoughts, portrait_url, welcome, questions, birth_label, death_label, status, sort_order, sea_group, character_type
from sages
where status = 'online'
order by sort_order, id`

// ListOnline 返回全部上架智者，按排序位升序。
func (r *SageRepository) ListOnline(ctx context.Context) ([]catalog.Sage, error) {
	rows, err := r.pool.Query(ctx, listOnlineQuery)
	if err != nil {
		return nil, fmt.Errorf("query online sages: %w", err)
	}
	defer rows.Close()

	sages := make([]catalog.Sage, 0, 54)
	for rows.Next() {
		var (
			sage   catalog.Sage
			status string
		)
		if err := rows.Scan(
			&sage.ID,
			&sage.Name,
			&sage.Title,
			&sage.Thoughts,
			&sage.PortraitURL,
			&sage.Welcome,
			&sage.Questions,
			&sage.BirthLabel,
			&sage.DeathLabel,
			&status,
			&sage.SortOrder,
			&sage.SeaGroup,
			&sage.CharacterType,
		); err != nil {
			return nil, fmt.Errorf("scan online sage: %w", err)
		}
		sage.Status = catalog.Status(status)
		sage.LifeLabel = catalog.DeriveLifeLabel(sage.BirthLabel, sage.DeathLabel)
		sages = append(sages, sage)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate online sages: %w", err)
	}
	return sages, nil
}
