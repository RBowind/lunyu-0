package postgres

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

// GuestQuotaRepository 在事务里判定并扣减游客免费次数。
type GuestQuotaRepository struct {
	pool *pgxpool.Pool
}

// NewGuestQuotaRepository 装配游客次数仓储。
func NewGuestQuotaRepository(pool *pgxpool.Pool) *GuestQuotaRepository {
	return &GuestQuotaRepository{pool: pool}
}

// Remaining 只读报告设备与出口两侧剩余次数的较小值，不写库。
// 没有记录按 0 次已用；出口窗口到期按 0 次已用。
func (r *GuestQuotaRepository) Remaining(
	ctx context.Context, deviceID string, ip netip.Addr, now time.Time,
) (int, error) {
	var deviceUsed int
	err := r.pool.QueryRow(ctx,
		"select free_used from guest_devices where device_id = $1", deviceID,
	).Scan(&deviceUsed)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("read guest device: %w", err)
	}

	var ipUsed int
	var windowStart time.Time
	err = r.pool.QueryRow(ctx,
		"select free_used, window_started_at from guest_ip_usage where ip = $1::inet", ip.String(),
	).Scan(&ipUsed, &windowStart)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("read guest ip usage: %w", err)
	}

	usage := conversation.GuestUsage{DeviceUsed: deviceUsed, IPUsed: ipUsed, IPWindowStart: windowStart}
	return usage.Remaining(now), nil
}

// Consume 先锁住设备与出口两行再判定，两侧都还有剩余时各加 1。
// 任一侧用尽时返回 ErrGuestExhausted，事务回滚，一轮也不建。
func (r *GuestQuotaRepository) Consume(ctx context.Context, deviceID string, ip netip.Addr, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin guest quota: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	ipText := ip.String()
	if _, err := tx.Exec(ctx,
		"insert into guest_devices (device_id, first_seen_at, last_seen_at) values ($1, $2, $2) "+
			"on conflict (device_id) do nothing",
		deviceID, now,
	); err != nil {
		return fmt.Errorf("ensure guest device: %w", err)
	}
	var deviceUsed int
	if err := tx.QueryRow(ctx,
		"select free_used from guest_devices where device_id = $1 for update", deviceID,
	).Scan(&deviceUsed); err != nil {
		return fmt.Errorf("lock guest device: %w", err)
	}

	if _, err := tx.Exec(ctx,
		"insert into guest_ip_usage (ip, window_started_at) values ($1::inet, $2) "+
			"on conflict (ip) do nothing",
		ipText, now,
	); err != nil {
		return fmt.Errorf("ensure guest ip usage: %w", err)
	}
	var ipUsed int
	var windowStart time.Time
	if err := tx.QueryRow(ctx,
		"select free_used, window_started_at from guest_ip_usage where ip = $1::inet for update", ipText,
	).Scan(&ipUsed, &windowStart); err != nil {
		return fmt.Errorf("lock guest ip usage: %w", err)
	}

	usage := conversation.GuestUsage{DeviceUsed: deviceUsed, IPUsed: ipUsed, IPWindowStart: windowStart}
	if !usage.Allowed(now) {
		return app.ErrGuestExhausted
	}
	next := usage.AfterRound(now)

	if _, err := tx.Exec(ctx,
		"update guest_devices set free_used = $2, last_ip = $3::inet, last_seen_at = $4 where device_id = $1",
		deviceID, next.DeviceUsed, ipText, now,
	); err != nil {
		return fmt.Errorf("consume guest device: %w", err)
	}
	if _, err := tx.Exec(ctx,
		"update guest_ip_usage set free_used = $2, window_started_at = $3 where ip = $1::inet",
		ipText, next.IPUsed, next.IPWindowStart,
	); err != nil {
		return fmt.Errorf("consume guest ip usage: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit guest quota: %w", err)
	}
	return nil
}
