package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	accountapp "lunyu/internal/app/account"
	"lunyu/internal/domain/wallet"
)

// grantInitial 是钱包上下文唯一的开户入账路径，只由开户事务调用：先备好余额行，
// 再写计费键唯一的流水，只有流水真的写下时才把余额加上去。
func grantInitial(ctx context.Context, tx pgx.Tx, accountID string, at time.Time) error {
	if _, err := tx.Exec(ctx,
		"insert into wallets (account_id, balance_fish, updated_at) values ($1, 0, $2) on conflict (account_id) do nothing",
		accountID, at,
	); err != nil {
		return fmt.Errorf("insert wallet: %w", err)
	}

	tag, err := tx.Exec(ctx,
		"insert into ledger_entries (id, account_id, kind, amount_fish, ref_type, ref_id, idempotency_key, created_at) "+
			"values ($1, $2, $3, $4, $5, $6, $7, $8) on conflict (idempotency_key) do nothing",
		accountapp.NewID(), accountID, string(wallet.KindGrantInitial), wallet.InitialGrantFish,
		string(wallet.RefAccount), accountID, wallet.InitialGrantKey(accountID), at,
	)
	if err != nil {
		return fmt.Errorf("insert initial grant: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return nil
	}

	if _, err := tx.Exec(ctx,
		"update wallets set balance_fish = balance_fish + $2, updated_at = $3 where account_id = $1",
		accountID, wallet.InitialGrantFish, at,
	); err != nil {
		return fmt.Errorf("credit wallet: %w", err)
	}
	return nil
}
