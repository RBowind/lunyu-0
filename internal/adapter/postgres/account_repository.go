package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	accountapp "lunyu/internal/app/account"
	"lunyu/internal/domain/account"
)

// AccountRepository 读写账号与资料；开户时的初始额度入账复用钱包上下文的入账函数。
type AccountRepository struct {
	pool *pgxpool.Pool
}

// NewAccountRepository 装配账号仓储。
func NewAccountRepository(pool *pgxpool.Pool) *AccountRepository {
	return &AccountRepository{pool: pool}
}

const accountColumns = "id, account_ref, nick, avatar_mark, profile_completed_at, created_at"

// Provision 在一条事务里建账号、钱包与初始额度流水；账号已存在时只读返回余额。
func (r *AccountRepository) Provision(ctx context.Context, accountRef string, now time.Time) (account.Account, int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return account.Account{}, 0, fmt.Errorf("begin provision account: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	tag, err := tx.Exec(ctx,
		"insert into accounts (id, account_ref, created_at) values ($1, $2, $3) on conflict (account_ref) do nothing",
		accountapp.NewID(), accountRef, now,
	)
	if err != nil {
		return account.Account{}, 0, fmt.Errorf("insert account: %w", err)
	}

	item, err := scanAccount(tx.QueryRow(ctx,
		"select "+accountColumns+" from accounts where account_ref = $1", accountRef,
	))
	if err != nil {
		return account.Account{}, 0, fmt.Errorf("read provisioned account: %w", err)
	}

	if tag.RowsAffected() == 1 {
		if err := grantInitial(ctx, tx, item.ID, now); err != nil {
			return account.Account{}, 0, err
		}
	}

	var balance int64
	if err := tx.QueryRow(ctx,
		"select balance_fish from wallets where account_id = $1", item.ID,
	).Scan(&balance); err != nil {
		return account.Account{}, 0, fmt.Errorf("read wallet: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return account.Account{}, 0, fmt.Errorf("commit provision account: %w", err)
	}
	return item, balance, nil
}

// UpdateProfile 写入昵称、头像标记与资料完成时刻。
func (r *AccountRepository) UpdateProfile(ctx context.Context, accountID, nick, avatarMark string, at time.Time) error {
	tag, err := r.pool.Exec(ctx,
		"update accounts set nick = $2, avatar_mark = $3, profile_completed_at = $4 where id = $1",
		accountID, nick, avatarMark, at,
	)
	if err != nil {
		return fmt.Errorf("update profile: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return accountapp.ErrAccountNotFound
	}
	return nil
}

// ClaimGuestConversations 在一条事务里把游客名下的会话改挂到账号。
// 语句只匹配 owner_type 为 guest 的行，已改挂的会话不会再被选中，因此重复认领改挂零条。
func (r *AccountRepository) ClaimGuestConversations(ctx context.Context, guestKey, accountKey string) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin claim guest conversations: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	tag, err := tx.Exec(ctx,
		"update conversations set owner_type = 'account', owner_key = $2 "+
			"where owner_type = 'guest' and owner_key = $1",
		guestKey, accountKey,
	)
	if err != nil {
		return 0, fmt.Errorf("claim guest conversations: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit claim guest conversations: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// ProfileCompleted 报告该账号标识的资料是否已补齐；账号还没开户时按未完成处理。
func (r *AccountRepository) ProfileCompleted(ctx context.Context, accountRef string) (bool, error) {
	var completed bool
	err := r.pool.QueryRow(ctx,
		"select profile_completed_at is not null from accounts where account_ref = $1", accountRef,
	).Scan(&completed)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check profile completed: %w", err)
	}
	return completed, nil
}

func scanAccount(row pgx.Row) (account.Account, error) {
	var item account.Account
	if err := row.Scan(&item.ID, &item.Ref, &item.Nick, &item.AvatarMark, &item.ProfileCompletedAt, &item.CreatedAt); err != nil {
		return account.Account{}, err
	}
	return item, nil
}
