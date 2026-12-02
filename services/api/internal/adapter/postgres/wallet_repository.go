package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	accountapp "lunyu/internal/app/account"
	walletapp "lunyu/internal/app/wallet"
	"lunyu/internal/domain/code"
	"lunyu/internal/domain/wallet"
)

// WalletRepository 是钱包上下文的存储实现：扣费流水与余额只在它的扣费事务里一起写。
type WalletRepository struct {
	pool *pgxpool.Pool
}

// NewWalletRepository 装配钱包仓储。
func NewWalletRepository(pool *pgxpool.Pool) *WalletRepository {
	return &WalletRepository{pool: pool}
}

// Balance 读账号当前余额；账号或余额行缺失时返回 ErrWalletMissing，不当成零。
func (r *WalletRepository) Balance(ctx context.Context, accountRef string) (int64, error) {
	var balance int64
	err := r.pool.QueryRow(ctx,
		"select w.balance_fish from wallets w join accounts a on a.id = w.account_id where a.account_ref = $1",
		accountRef,
	).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, walletapp.ErrWalletMissing
	}
	if err != nil {
		return 0, fmt.Errorf("read balance: %w", err)
	}
	return balance, nil
}

// Charge 为一条应答写扣费流水，并用带条件的更新扣减余额：同一应答靠计费键去重，
// 余额不足这一条时不写流水，余额也不会被扣成负数。
func (r *WalletRepository) Charge(
	ctx context.Context,
	accountRef, roundID, messageID string,
	at time.Time,
) (walletapp.ChargeResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return walletapp.ChargeResult{}, fmt.Errorf("begin charge: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	accountID, found, err := accountIDByRef(ctx, tx, accountRef)
	if err != nil {
		return walletapp.ChargeResult{}, err
	}
	if !found {
		return walletapp.ChargeResult{Status: walletapp.ChargeInsufficient}, nil
	}

	entry := wallet.ChargeEntry(walletapp.NewID(), accountID, roundID, messageID)
	tag, err := tx.Exec(ctx,
		"insert into ledger_entries (id, account_id, kind, amount_fish, ref_type, ref_id, idempotency_key, created_at) "+
			"values ($1, $2, $3, $4, $5, $6, $7, $8) on conflict (idempotency_key) do nothing",
		entry.ID, entry.AccountID, string(entry.Kind), entry.AmountFish,
		string(entry.RefType), entry.RefID, entry.IdempotencyKey, at,
	)
	if err != nil {
		return walletapp.ChargeResult{}, fmt.Errorf("insert charge: %w", err)
	}
	if tag.RowsAffected() != 1 {
		// 这条应答已经计过费：只把当前余额带回去，不再扣。
		balance, err := balanceInTx(ctx, tx, accountID)
		if err != nil {
			return walletapp.ChargeResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return walletapp.ChargeResult{}, fmt.Errorf("commit repeated charge: %w", err)
		}
		return walletapp.ChargeResult{Status: walletapp.ChargeRepeated, BalanceFish: balance}, nil
	}

	var balance int64
	err = tx.QueryRow(ctx,
		"update wallets set balance_fish = balance_fish - $2, updated_at = $3 "+
			"where account_id = $1 and balance_fish >= $2 returning balance_fish",
		accountID, wallet.AnswerChargeFish, at,
	).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		// 余额不足：事务回滚，刚写的流水一并撤掉。
		balance, err := balanceInTx(ctx, tx, accountID)
		if err != nil {
			return walletapp.ChargeResult{}, err
		}
		return walletapp.ChargeResult{Status: walletapp.ChargeInsufficient, BalanceFish: balance}, nil
	}
	if err != nil {
		return walletapp.ChargeResult{}, fmt.Errorf("debit wallet: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return walletapp.ChargeResult{}, fmt.Errorf("commit charge: %w", err)
	}
	return walletapp.ChargeResult{Status: walletapp.ChargeApplied, BalanceFish: balance}, nil
}

func accountIDByRef(ctx context.Context, tx pgx.Tx, accountRef string) (string, bool, error) {
	var accountID string
	err := tx.QueryRow(ctx, "select id from accounts where account_ref = $1", accountRef).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("find account: %w", err)
	}
	return accountID, true, nil
}

func balanceInTx(ctx context.Context, tx pgx.Tx, accountID string) (int64, error) {
	var balance int64
	err := tx.QueryRow(ctx, "select balance_fish from wallets where account_id = $1", accountID).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, walletapp.ErrWalletMissing
	}
	if err != nil {
		return 0, fmt.Errorf("read balance: %w", err)
	}
	return balance, nil
}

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

// Redeem 兑换补额码：码表取值、兑换记录、入账流水与余额都在同一条事务里。
// 兑换记录的唯一约束冲突直接判为码已用过，不作先查后写。
func (r *WalletRepository) Redeem(
	ctx context.Context,
	accountID, normalizedCode string,
	at time.Time,
) (walletapp.RedeemResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return walletapp.RedeemResult{}, fmt.Errorf("begin redeem: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	kind, amount, err := activeCode(ctx, tx, normalizedCode)
	if err != nil {
		return walletapp.RedeemResult{}, err
	}

	redemptionID := walletapp.NewID()
	tag, err := tx.Exec(ctx,
		"insert into code_redemptions (id, code_kind, code, account_id, amount_fish, created_at) "+
			"values ($1, $2, $3, $4, $5, $6) on conflict do nothing",
		redemptionID, string(kind), normalizedCode, accountID, amount, at,
	)
	if err != nil {
		return walletapp.RedeemResult{}, fmt.Errorf("insert redemption: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return walletapp.RedeemResult{}, walletapp.ErrCodeUsed
	}

	entryKind := wallet.KindInvite
	if kind == code.KindRedeem {
		entryKind = wallet.KindRedeem
	}
	entry := wallet.Entry{
		ID:             walletapp.NewID(),
		AccountID:      accountID,
		Kind:           entryKind,
		AmountFish:     amount,
		RefType:        wallet.RefCode,
		RefID:          redemptionID,
		IdempotencyKey: redemptionID,
	}
	if _, err := tx.Exec(ctx,
		"insert into ledger_entries (id, account_id, kind, amount_fish, ref_type, ref_id, idempotency_key, created_at) "+
			"values ($1, $2, $3, $4, $5, $6, $7, $8)",
		entry.ID, entry.AccountID, string(entry.Kind), entry.AmountFish,
		string(entry.RefType), entry.RefID, entry.IdempotencyKey, at,
	); err != nil {
		return walletapp.RedeemResult{}, fmt.Errorf("insert redemption entry: %w", err)
	}

	var balance int64
	if err := tx.QueryRow(ctx,
		"update wallets set balance_fish = balance_fish + $2, updated_at = $3 where account_id = $1 returning balance_fish",
		accountID, amount, at,
	).Scan(&balance); err != nil {
		return walletapp.RedeemResult{}, fmt.Errorf("credit redeem wallet: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return walletapp.RedeemResult{}, fmt.Errorf("commit redeem: %w", err)
	}
	return walletapp.RedeemResult{AmountFish: int64(amount), BalanceFish: balance, Kind: kind}, nil
}

// activeCode 先查邀请码再查兑换码；作废或不存在都按码无效返回。
func activeCode(ctx context.Context, tx pgx.Tx, normalizedCode string) (code.Kind, int, error) {
	kind := code.KindInvite
	var (
		amount int
		status string
	)
	err := tx.QueryRow(ctx,
		"select amount_fish, status from invite_codes where code = $1", normalizedCode,
	).Scan(&amount, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		kind = code.KindRedeem
		err = tx.QueryRow(ctx,
			"select amount_fish, status from redeem_codes where code = $1", normalizedCode,
		).Scan(&amount, &status)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, walletapp.ErrCodeInvalid
	}
	if err != nil {
		return "", 0, fmt.Errorf("read code: %w", err)
	}
	if status != code.StatusActive {
		return "", 0, walletapp.ErrCodeInvalid
	}
	return kind, amount, nil
}
