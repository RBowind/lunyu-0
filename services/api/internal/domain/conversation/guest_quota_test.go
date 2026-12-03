package conversation_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/domain/conversation"
)

var _ = Describe("游客次数", func() {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

	It("两侧都没用过时按上限给满", func() {
		usage := conversation.GuestUsage{}

		Expect(usage.DeviceRemaining()).To(Equal(conversation.GuestFreeRounds))
		Expect(usage.IPRemaining(now)).To(Equal(conversation.GuestFreeRounds))
		Expect(usage.Remaining(now)).To(Equal(conversation.GuestFreeRounds))
		Expect(usage.Allowed(now)).To(BeTrue())
	})

	It("设备侧用尽时出口还有剩余也不放行", func() {
		usage := conversation.GuestUsage{DeviceUsed: conversation.GuestFreeRounds, IPUsed: 1, IPWindowStart: now}

		Expect(usage.DeviceRemaining()).To(BeZero())
		Expect(usage.Remaining(now)).To(BeZero())
		Expect(usage.Allowed(now)).To(BeFalse())
	})

	It("出口侧用尽时设备还有剩余也不放行", func() {
		usage := conversation.GuestUsage{DeviceUsed: 1, IPUsed: conversation.GuestFreeRounds, IPWindowStart: now}

		Expect(usage.IPRemaining(now)).To(BeZero())
		Expect(usage.Allowed(now)).To(BeFalse())
	})

	It("两侧都还有剩余时取较小值", func() {
		Expect((conversation.GuestUsage{DeviceUsed: 2, IPUsed: 1, IPWindowStart: now}).Remaining(now)).To(Equal(1))
		Expect((conversation.GuestUsage{DeviceUsed: 1, IPUsed: 2, IPWindowStart: now}).Remaining(now)).To(Equal(1))
	})

	It("出口窗口满 30 天归零重计，设备侧不随窗口恢复", func() {
		usage := conversation.GuestUsage{
			DeviceUsed:    conversation.GuestFreeRounds,
			IPUsed:        conversation.GuestFreeRounds,
			IPWindowStart: now.Add(-30 * 24 * time.Hour),
		}

		Expect(usage.IPWindowExpired(now)).To(BeTrue())
		Expect(usage.IPRemaining(now)).To(Equal(conversation.GuestFreeRounds))
		Expect(usage.DeviceRemaining()).To(BeZero())
		Expect(usage.Allowed(now)).To(BeFalse())
	})

	It("出口窗口未满 30 天仍按已用次数算", func() {
		usage := conversation.GuestUsage{IPUsed: conversation.GuestFreeRounds, IPWindowStart: now.Add(-30*24*time.Hour + time.Second)}

		Expect(usage.IPWindowExpired(now)).To(BeFalse())
		Expect(usage.IPRemaining(now)).To(BeZero())
	})

	It("扣一轮时两侧各加 1", func() {
		usage := conversation.GuestUsage{DeviceUsed: 1, IPUsed: 1, IPWindowStart: now}

		next := usage.AfterRound(now)

		Expect(next.DeviceUsed).To(Equal(2))
		Expect(next.IPUsed).To(Equal(2))
		Expect(next.IPWindowStart).To(Equal(now))
	})

	It("扣一轮时出口窗口过期则从零重计", func() {
		usage := conversation.GuestUsage{DeviceUsed: 1, IPUsed: conversation.GuestFreeRounds, IPWindowStart: now.Add(-31 * 24 * time.Hour)}

		next := usage.AfterRound(now)

		Expect(next.DeviceUsed).To(Equal(2))
		Expect(next.IPUsed).To(Equal(1))
		Expect(next.IPWindowStart).To(Equal(now))
	})

	It("第一次计数以本轮时刻作为窗口起点", func() {
		next := conversation.GuestUsage{}.AfterRound(now)

		Expect(next.DeviceUsed).To(Equal(1))
		Expect(next.IPUsed).To(Equal(1))
		Expect(next.IPWindowStart).To(Equal(now))
	})
})
