package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/adapter/postgres"
	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

func guestQuotaRepo() *postgres.GuestQuotaRepository {
	return postgres.NewGuestQuotaRepository(pool)
}

func guestDeviceUsed(ctx context.Context, deviceID string) int {
	var used int
	Expect(pool.QueryRow(ctx, "select free_used from guest_devices where device_id = $1", deviceID).Scan(&used)).To(Succeed())
	return used
}

func guestIPUsed(ctx context.Context) int {
	var used int
	Expect(pool.QueryRow(ctx, "select free_used from guest_ip_usage where ip = '203.0.113.9'::inet").Scan(&used)).To(Succeed())
	return used
}

var _ = Describe("游客次数存储", func() {
	var (
		base = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
		ip1  = netip.MustParseAddr("203.0.113.9")
		ip2  = netip.MustParseAddr("198.51.100.7")
	)

	BeforeEach(func() {
		migrate()
	})

	It("三轮之后第四轮被拒，计数最多停在 3", func(ctx SpecContext) {
		for round := 0; round < 3; round++ {
			Expect(guestQuotaRepo().Consume(ctx, "device-1", ip1, base.Add(time.Duration(round)*time.Minute))).To(Succeed())
		}

		err := guestQuotaRepo().Consume(ctx, "device-1", ip1, base.Add(3*time.Minute))

		Expect(errors.Is(err, app.ErrGuestExhausted)).To(BeTrue())
		Expect(guestDeviceUsed(ctx, "device-1")).To(Equal(3))
		Expect(guestIPUsed(ctx)).To(Equal(3))
	})

	It("换设备标识但同一出口仍按出口计数", func(ctx SpecContext) {
		for round := 0; round < 3; round++ {
			Expect(guestQuotaRepo().Consume(ctx, fmt.Sprintf("device-%d", round), ip1, base)).To(Succeed())
		}

		err := guestQuotaRepo().Consume(ctx, "device-2", ip1, base)

		Expect(errors.Is(err, app.ErrGuestExhausted)).To(BeTrue())
		Expect(guestIPUsed(ctx)).To(Equal(3))
	})

	It("同一设备换出口仍按设备计数", func(ctx SpecContext) {
		for round := 0; round < 3; round++ {
			Expect(guestQuotaRepo().Consume(ctx, "device-1", ip1, base)).To(Succeed())
		}

		err := guestQuotaRepo().Consume(ctx, "device-1", ip2, base)

		Expect(errors.Is(err, app.ErrGuestExhausted)).To(BeTrue())
		Expect(guestDeviceUsed(ctx, "device-1")).To(Equal(3))
	})

	It("并发开轮撞部分唯一索引时只扣一次次数", func(ctx SpecContext) {
		sageID := 3
		item := conversation.Conversation{
			ID: app.NewID(), Kind: conversation.KindSingle,
			OwnerType: conversation.OwnerGuest, OwnerKey: "device-race", SageID: &sageID,
			CreatedAt: base, LastActivityAt: base,
		}
		Expect(conversationRepo().CreateConversation(ctx, item)).To(Succeed())

		// 两个请求同时判定配额、同时建轮：后到的那条撞 uq_rounds_generating，
		// 整条事务回滚，配额扣减也随之撤销，不能白扣一次。
		var (
			wait sync.WaitGroup
			errs [2]error
		)
		for index := range errs {
			wait.Add(1)
			go func(index int) {
				defer wait.Done()
				now := base.Add(time.Duration(index) * time.Millisecond)
				round := conversation.Round{
					ID: app.NewID(), ConversationID: item.ID, RequestID: fmt.Sprintf("req-race-%d", index),
					Trigger: conversation.TriggerQuestion, UserInput: "怎么做事",
					Status: conversation.RoundGenerating, CreatedAt: now, UpdatedAt: now,
				}
				user := conversation.Message{
					ID: app.NewID(), ConversationID: item.ID, RoundID: round.ID,
					Role: conversation.RoleUser, Content: "怎么做事",
					Status: conversation.MessageDone, CreatedAt: now,
				}
				seat := 1
				reply := conversation.Message{
					ID: app.NewID(), ConversationID: item.ID, RoundID: round.ID,
					Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
					Status: conversation.MessageThinking, CreatedAt: now,
				}
				_, _, _, errs[index] = conversationRepo().CreateRound(
					context.Background(), round, user, reply,
					&app.GuestQuotaClaim{DeviceID: "device-race", IP: ip1, At: now},
				)
			}(index)
		}
		wait.Wait()

		applied, conflicts := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				applied++
			case errors.Is(err, app.ErrRoundInProgress):
				conflicts++
			default:
				Expect(err).NotTo(HaveOccurred())
			}
		}
		Expect(applied).To(Equal(1))
		Expect(conflicts).To(Equal(1))
		Expect(guestDeviceUsed(ctx, "device-race")).To(Equal(1))
		Expect(guestIPUsed(ctx)).To(Equal(1))
		Expect(countRows(ctx, "rounds")).To(Equal(1))
	})

	It("首次计数记下设备首次与最后出现时刻，之后只更新最后出现", func(ctx SpecContext) {
		Expect(guestQuotaRepo().Consume(ctx, "device-1", ip1, base)).To(Succeed())
		Expect(guestQuotaRepo().Consume(ctx, "device-1", ip1, base.Add(time.Minute))).To(Succeed())

		var firstSeen, lastSeen time.Time
		var lastIP string
		Expect(pool.QueryRow(ctx,
			"select first_seen_at, last_seen_at, host(last_ip) from guest_devices where device_id = $1", "device-1",
		).Scan(&firstSeen, &lastSeen, &lastIP)).To(Succeed())
		Expect(firstSeen).To(BeTemporally("==", base, time.Microsecond))
		Expect(lastSeen).To(BeTemporally("==", base.Add(time.Minute), time.Microsecond))
		Expect(lastIP).To(Equal("203.0.113.9"))
	})

	It("出口窗口满 30 天后归零重计", func(ctx SpecContext) {
		for round := 0; round < 3; round++ {
			Expect(guestQuotaRepo().Consume(ctx, "device-1", ip1, base)).To(Succeed())
		}
		_, err := pool.Exec(ctx,
			"update guest_ip_usage set window_started_at = $2 where ip = $1::inet", "203.0.113.9", base.Add(-31*24*time.Hour))
		Expect(err).NotTo(HaveOccurred())

		Expect(guestQuotaRepo().Consume(ctx, "device-2", ip1, base)).To(Succeed())

		Expect(guestIPUsed(ctx)).To(Equal(1))
		var windowStart time.Time
		Expect(pool.QueryRow(ctx,
			"select window_started_at from guest_ip_usage where ip = $1::inet", "203.0.113.9",
		).Scan(&windowStart)).To(Succeed())
		Expect(windowStart).To(BeTemporally("==", base, time.Microsecond))
	})

	It("用尽的尝试不落库", func(ctx SpecContext) {
		for round := 0; round < 3; round++ {
			Expect(guestQuotaRepo().Consume(ctx, "device-1", ip1, base)).To(Succeed())
		}

		Expect(errors.Is(guestQuotaRepo().Consume(ctx, "device-2", ip1, base), app.ErrGuestExhausted)).To(BeTrue())

		var devices int
		Expect(pool.QueryRow(ctx, "select count(*) from guest_devices where device_id = $1", "device-2").Scan(&devices)).To(Succeed())
		Expect(devices).To(BeZero())
		Expect(guestIPUsed(ctx)).To(Equal(3))
	})
})
