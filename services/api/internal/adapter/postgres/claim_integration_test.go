package postgres_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/adapter/postgres"
)

type storedConversation struct {
	ID             string
	Kind           string
	OwnerType      string
	OwnerKey       string
	SageID         *int
	Seats          []int32
	CreatedAt      time.Time
	LastActivityAt time.Time
}

type storedMessage struct {
	ID      string
	Seq     int
	Role    string
	Content string
	Status  string
}

func seedConversation(ctx context.Context, id, ownerType, ownerKey string, sageID int, lastActivity time.Time) {
	_, err := pool.Exec(ctx,
		"insert into conversations (id, kind, owner_type, owner_key, sage_id, created_at, last_activity_at) "+
			"values ($1, 'single', $2, $3, $4, $5, $5)",
		id, ownerType, ownerKey, sageID, lastActivity,
	)
	Expect(err).NotTo(HaveOccurred())
}

func seedRound(ctx context.Context, conversationID, roundID string, seq int) {
	_, err := pool.Exec(ctx,
		"insert into rounds (id, conversation_id, seq, request_id, trigger, user_input, status) "+
			"values ($1, $2, $3, $4, 'question', '你好', 'settled')",
		roundID, conversationID, seq, "req-"+roundID,
	)
	Expect(err).NotTo(HaveOccurred())
}

func seedMessage(ctx context.Context, id, conversationID, roundID string, seq int, role, content, status string, sageID, seatOrder *int) {
	_, err := pool.Exec(ctx,
		"insert into messages (id, conversation_id, round_id, seq, role, sage_id, seat_order, content, status) "+
			"values ($1, $2, $3, $4, $5, $6, $7, $8, $9)",
		id, conversationID, roundID, seq, role, sageID, seatOrder, content, status,
	)
	Expect(err).NotTo(HaveOccurred())
}

func readConversations(ctx context.Context) map[string]storedConversation {
	rows, err := pool.Query(ctx,
		"select id::text, kind, owner_type, owner_key, sage_id, seats, created_at, last_activity_at from conversations",
	)
	Expect(err).NotTo(HaveOccurred())
	defer rows.Close()

	items := make(map[string]storedConversation)
	for rows.Next() {
		var item storedConversation
		Expect(rows.Scan(&item.ID, &item.Kind, &item.OwnerType, &item.OwnerKey, &item.SageID,
			&item.Seats, &item.CreatedAt, &item.LastActivityAt)).To(Succeed())
		items[item.ID] = item
	}
	Expect(rows.Err()).NotTo(HaveOccurred())
	return items
}

func readMessages(ctx context.Context, conversationID string) []storedMessage {
	rows, err := pool.Query(ctx,
		"select id::text, seq, role, content, status from messages where conversation_id = $1 order by seq",
		conversationID,
	)
	Expect(err).NotTo(HaveOccurred())
	defer rows.Close()

	var items []storedMessage
	for rows.Next() {
		var item storedMessage
		Expect(rows.Scan(&item.ID, &item.Seq, &item.Role, &item.Content, &item.Status)).To(Succeed())
		items = append(items, item)
	}
	Expect(rows.Err()).NotTo(HaveOccurred())
	return items
}

var _ = Describe("认领游客会话", func() {
	var repository *postgres.AccountRepository

	BeforeEach(func() {
		migrate()
		repository = newAccountRepository()
	})

	It("把游客名下的会话改挂到账号，账号原有会话照旧保留", func(ctx SpecContext) {
		seeded := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		seedConversation(ctx, "11111111-1111-4111-8111-111111111111", "guest", "guest-1", 3, seeded)
		seedConversation(ctx, "22222222-2222-4222-8222-222222222222", "guest", "guest-1", 5, seeded.Add(time.Minute))
		seedConversation(ctx, "33333333-3333-4333-8333-333333333333", "account", "web-ref", 3, seeded)

		claimed, err := repository.ClaimGuestConversations(ctx, "guest-1", "web-ref")

		Expect(err).NotTo(HaveOccurred())
		Expect(claimed).To(Equal(2))
		items := readConversations(ctx)
		Expect(items).To(HaveLen(3))
		for _, id := range []string{
			"11111111-1111-4111-8111-111111111111",
			"22222222-2222-4222-8222-222222222222",
			"33333333-3333-4333-8333-333333333333",
		} {
			Expect(items[id].OwnerType).To(Equal("account"))
			Expect(items[id].OwnerKey).To(Equal("web-ref"))
		}
		Expect(items["33333333-3333-4333-8333-333333333333"].CreatedAt).To(BeTemporally("==", seeded))
	})

	It("重复认领返回零且不重复改挂", func(ctx SpecContext) {
		seeded := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		seedConversation(ctx, "44444444-4444-4444-8444-444444444444", "guest", "guest-2", 3, seeded)

		first, err := repository.ClaimGuestConversations(ctx, "guest-2", "web-ref")
		Expect(err).NotTo(HaveOccurred())
		Expect(first).To(Equal(1))

		second, err := repository.ClaimGuestConversations(ctx, "guest-2", "web-ref")
		Expect(err).NotTo(HaveOccurred())
		Expect(second).To(BeZero())

		items := readConversations(ctx)
		Expect(items).To(HaveLen(1))
		Expect(items["44444444-4444-4444-8444-444444444444"].OwnerKey).To(Equal("web-ref"))
	})

	It("认领前后会话内容逐条一致", func(ctx SpecContext) {
		seeded := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		conversationID := "55555555-5555-4555-8555-555555555555"
		seedConversation(ctx, conversationID, "guest", "guest-3", 3, seeded)
		seedRound(ctx, conversationID, "66666666-6666-4666-8666-666666666666", 1)
		sageID, seatOrder := 3, 1
		seedMessage(ctx, "77777777-7777-4777-8777-777777777777", conversationID,
			"66666666-6666-4666-8666-666666666666", 1, "user", "你怎么看", "done", nil, nil)
		seedMessage(ctx, "88888888-8888-4888-8888-888888888888", conversationID,
			"66666666-6666-4666-8666-666666666666", 2, "sage", "慢慢想", "done", &sageID, &seatOrder)

		before := readMessages(ctx, conversationID)
		beforeConversation := readConversations(ctx)[conversationID]

		claimed, err := repository.ClaimGuestConversations(ctx, "guest-3", "web-ref")
		Expect(err).NotTo(HaveOccurred())
		Expect(claimed).To(Equal(1))

		Expect(readMessages(ctx, conversationID)).To(Equal(before))
		after := readConversations(ctx)[conversationID]
		Expect(after.ID).To(Equal(beforeConversation.ID))
		Expect(after.Kind).To(Equal(beforeConversation.Kind))
		Expect(after.SageID).To(Equal(beforeConversation.SageID))
		Expect(after.Seats).To(Equal(beforeConversation.Seats))
		Expect(after.CreatedAt).To(BeTemporally("==", beforeConversation.CreatedAt))
		Expect(after.LastActivityAt).To(BeTemporally("==", beforeConversation.LastActivityAt))
	})

	It("没有对应会话时返回零", func(ctx SpecContext) {
		claimed, err := repository.ClaimGuestConversations(ctx, "guest-missing", "web-ref")

		Expect(err).NotTo(HaveOccurred())
		Expect(claimed).To(BeZero())
	})

	It("认领不动游客次数", func(ctx SpecContext) {
		seeded := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		seedConversation(ctx, "99999999-9999-4999-8999-999999999999", "guest", "guest-4", 3, seeded)
		_, err := pool.Exec(ctx,
			"insert into guest_devices (device_id, free_used) values ('guest-4', 2)",
		)
		Expect(err).NotTo(HaveOccurred())
		_, err = pool.Exec(ctx, "insert into guest_ip_usage (ip, free_used) values ('203.0.113.9', 2)")
		Expect(err).NotTo(HaveOccurred())

		_, err = repository.ClaimGuestConversations(ctx, "guest-4", "web-ref")
		Expect(err).NotTo(HaveOccurred())

		var deviceUsed, ipUsed int
		Expect(pool.QueryRow(ctx, "select free_used from guest_devices where device_id = 'guest-4'").
			Scan(&deviceUsed)).To(Succeed())
		Expect(pool.QueryRow(ctx, "select free_used from guest_ip_usage where ip = '203.0.113.9'").
			Scan(&ipUsed)).To(Succeed())
		Expect(deviceUsed).To(Equal(2))
		Expect(ipUsed).To(Equal(2))
	})
})
