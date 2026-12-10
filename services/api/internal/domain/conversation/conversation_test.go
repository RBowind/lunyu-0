package conversation_test

import (
	"strings"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/domain/conversation"
)

func TestConversationDomain(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "会话领域")
}

var _ = Describe("输入归一", func() {
	It("去掉首尾空白并保留中间原文", func() {
		Expect(conversation.NormalizeInput("  一个人怎样才算想清楚？\n")).To(Equal("一个人怎样才算想清楚？"))
	})

	It("超过上限按字截断，不截在半个字符上", func() {
		raw := strings.Repeat("论", conversation.MaxInputRunes) + "多余的字"

		got := conversation.NormalizeInput(raw)

		Expect([]rune(got)).To(HaveLen(conversation.MaxInputRunes))
		Expect(strings.HasSuffix(got, "论")).To(BeTrue())
	})

	It("空白输入归一为空串", func() {
		Expect(conversation.NormalizeInput(" \n\t ")).To(BeEmpty())
	})
})

var _ = Describe("会话归属", func() {
	created := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	conversationRow := conversation.Conversation{
		ID: "c1", Kind: conversation.KindSingle,
		OwnerType: conversation.OwnerAccount, OwnerKey: "dev:demo",
		CreatedAt: created, LastActivityAt: created,
	}

	It("类型与标识都一致才算属于该归属方", func() {
		Expect(conversationRow.BelongsTo(conversation.Owner{
			Type: conversation.OwnerAccount, Key: "dev:demo",
		})).To(BeTrue())
		Expect(conversationRow.BelongsTo(conversation.Owner{
			Type: conversation.OwnerGuest, Key: "dev:demo",
		})).To(BeFalse())
		Expect(conversationRow.BelongsTo(conversation.Owner{
			Type: conversation.OwnerAccount, Key: "dev:other",
		})).To(BeFalse())
	})
})
