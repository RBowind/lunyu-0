package postgres_test

import (
	"context"
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/adapter/postgres"
	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

var (
	conversationRepository *postgres.ConversationRepository
	sageDirectory          *postgres.ConversationSageDirectory
	councilSeats           = []int{3, 4, 1, 6, 15, 2, 5, 55}
)

func conversationRepo() *postgres.ConversationRepository {
	if conversationRepository == nil {
		conversationRepository = postgres.NewConversationRepository(pool)
	}
	return conversationRepository
}

func conversationSages() *postgres.ConversationSageDirectory {
	if sageDirectory == nil {
		sageDirectory = postgres.NewConversationSageDirectory(pool)
	}
	return sageDirectory
}

func newSingleConversation(ownerKey string, sageID int) conversation.Conversation {
	now := time.Now().UTC().Truncate(time.Millisecond)
	return conversation.Conversation{
		ID: app.NewID(), Kind: conversation.KindSingle,
		OwnerType: conversation.OwnerAccount, OwnerKey: ownerKey,
		SageID: &sageID, CreatedAt: now, LastActivityAt: now,
	}
}

func newRound(conversationID, requestID, input string) (conversation.Round, conversation.Message, conversation.Message) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	roundID := app.NewID()
	sageID := 3
	seat := 1
	round := conversation.Round{
		ID: roundID, ConversationID: conversationID, RequestID: requestID,
		Trigger: conversation.TriggerQuestion, UserInput: input,
		Status: conversation.RoundGenerating, CreatedAt: now, UpdatedAt: now,
	}
	user := conversation.Message{
		ID: app.NewID(), ConversationID: conversationID, RoundID: roundID,
		Role: conversation.RoleUser, Content: input, Status: conversation.MessageDone, CreatedAt: now,
	}
	reply := conversation.Message{
		ID: app.NewID(), ConversationID: conversationID, RoundID: roundID,
		Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
		Content: "", Status: conversation.MessageThinking, CreatedAt: now,
	}
	return round, user, reply
}

func seedMessages(ctx context.Context, conversationID string, count int) {
	roundID := app.NewID()
	_, err := pool.Exec(ctx,
		"insert into rounds (id, conversation_id, seq, request_id, trigger, user_input, status) "+
			"values ($1,$2,$3,$4,$5,$6,$7)",
		roundID, conversationID, 1, "seed", "question", "种子", "settled",
	)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	for seq := 1; seq <= count; seq++ {
		role := conversation.RoleUser
		var sageID *int
		var seatOrder *int
		if seq%2 == 0 {
			role = conversation.RoleSage
			sage := 3
			seat := 1
			sageID = &sage
			seatOrder = &seat
		}
		_, err := pool.Exec(ctx,
			"insert into messages (id, conversation_id, round_id, seq, role, sage_id, seat_order, content, status) "+
				"values ($1,$2,$3,$4,$5,$6,$7,$8,$9)",
			app.NewID(), conversationID, roundID, seq, string(role), sageID, seatOrder,
			"第"+itoa(seq)+"条", "done",
		)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
	}
}

func descendingSeqs(count int) []int {
	seqs := make([]int, 0, count)
	for seq := count; seq >= 1; seq-- {
		seqs = append(seqs, seq)
	}
	return seqs
}

var _ = Describe("会话存储", func() {
	BeforeEach(func() {
		migrate()
	})

	It("按归属方与智者取最近活跃的私聊", func(ctx SpecContext) {
		older := newSingleConversation("dev:demo", 3)
		older.ID = app.NewID()
		older.LastActivityAt = older.LastActivityAt.Add(-time.Hour)
		Expect(conversationRepo().CreateConversation(ctx, older)).To(Succeed())
		newer := newSingleConversation("dev:demo", 3)
		Expect(conversationRepo().CreateConversation(ctx, newer)).To(Succeed())
		other := newSingleConversation("dev:other", 3)
		Expect(conversationRepo().CreateConversation(ctx, other)).To(Succeed())

		found, ok, err := conversationRepo().FindLatestSingle(ctx,
			conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"}, 3)

		Expect(err).NotTo(HaveOccurred())
		Expect(ok).To(BeTrue())
		Expect(found.ID).To(Equal(newer.ID))
	})

	It("会话不存在时返回未找到", func(ctx SpecContext) {
		_, ok, err := conversationRepo().GetConversation(ctx, app.NewID())

		Expect(err).NotTo(HaveOccurred())
		Expect(ok).To(BeFalse())
	})

	It("一轮连同两条消息一次落库并按会话递增序号", func(ctx SpecContext) {
		item := newSingleConversation("dev:demo", 3)
		Expect(conversationRepo().CreateConversation(ctx, item)).To(Succeed())
		round, user, reply := newRound(item.ID, "req-1", "第一问")

		storedRound, storedUser, storedReply, err := conversationRepo().CreateRound(ctx, round, user, reply, nil)

		Expect(err).NotTo(HaveOccurred())
		Expect(storedRound.Seq).To(Equal(1))
		Expect(storedUser.Seq).To(Equal(1))
		Expect(storedReply.Seq).To(Equal(2))
		Expect(conversationRepo().SettleRound(ctx, round.ID, conversation.RoundSettled, 0, time.Now().UTC())).To(Succeed())

		secondRound, secondUser, secondReply := newRound(item.ID, "req-2", "第二问")
		storedSecond, storedSecondUser, storedSecondReply, err := conversationRepo().CreateRound(ctx, secondRound, secondUser, secondReply, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(storedSecond.Seq).To(Equal(2))
		Expect(storedSecondUser.Seq).To(Equal(3))
		Expect(storedSecondReply.Seq).To(Equal(4))
	})

	It("同一会话同一请求重复开轮被唯一约束拦下", func(ctx SpecContext) {
		item := newSingleConversation("dev:demo", 3)
		Expect(conversationRepo().CreateConversation(ctx, item)).To(Succeed())
		round, user, reply := newRound(item.ID, "req-1", "第一问")
		_, _, _, err := conversationRepo().CreateRound(ctx, round, user, reply, nil)
		Expect(err).NotTo(HaveOccurred())

		duplicate, duplicateUser, duplicateReply := newRound(item.ID, "req-1", "同一请求")
		_, _, _, err = conversationRepo().CreateRound(ctx, duplicate, duplicateUser, duplicateReply, nil)

		Expect(errors.Is(err, app.ErrRoundInProgress)).To(BeTrue())
	})

	It("同一会话已有生成中的轮时第二轮被部分唯一索引拦下", func(ctx SpecContext) {
		item := newSingleConversation("dev:demo", 3)
		Expect(conversationRepo().CreateConversation(ctx, item)).To(Succeed())
		round, user, reply := newRound(item.ID, "req-1", "第一问")
		_, _, _, err := conversationRepo().CreateRound(ctx, round, user, reply, nil)
		Expect(err).NotTo(HaveOccurred())

		round2, user2, reply2 := newRound(item.ID, "req-2", "第二问")
		_, _, _, err = conversationRepo().CreateRound(ctx, round2, user2, reply2, nil)

		Expect(errors.Is(err, app.ErrRoundInProgress)).To(BeTrue())
	})

	It("历史按序号倒序翻页，before 为排他游标", func(ctx SpecContext) {
		item := newSingleConversation("dev:demo", 3)
		Expect(conversationRepo().CreateConversation(ctx, item)).To(Succeed())
		for index := 1; index <= 3; index++ {
			round, user, reply := newRound(item.ID, "req-"+itoa(index), "第"+itoa(index)+"问")
			_, _, _, err := conversationRepo().CreateRound(ctx, round, user, reply, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(conversationRepo().SettleRound(ctx, round.ID, conversation.RoundSettled, 0, time.Now().UTC())).To(Succeed())
		}

		items, err := conversationRepo().ListMessages(ctx, item.ID, nil, 2)

		Expect(err).NotTo(HaveOccurred())
		Expect(items).To(HaveLen(2))
		Expect(items[0].Seq).To(Equal(6))
		Expect(items[1].Seq).To(Equal(5))

		before := 5
		older, err := conversationRepo().ListMessages(ctx, item.ID, &before, 10)
		Expect(err).NotTo(HaveOccurred())
		Expect(older).To(HaveLen(4))
		Expect(older[0].Seq).To(Equal(4))
	})

	It("65 条消息按 30/30/5 翻完，无重复无跳过", func(ctx SpecContext) {
		item := newSingleConversation("dev:demo", 4)
		Expect(conversationRepo().CreateConversation(ctx, item)).To(Succeed())
		seedMessages(ctx, item.ID, 65)

		list := app.NewListMessages(conversationRepo())
		owner := conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"}
		var seqs []int
		var before *int
		sizes := make([]int, 0, 3)
		for {
			input := app.ListMessagesInput{Owner: owner, ConversationID: item.ID, Before: before}
			page, err := list.Execute(ctx, input)
			Expect(err).NotTo(HaveOccurred())
			sizes = append(sizes, len(page.Items))
			for _, message := range page.Items {
				seqs = append(seqs, message.Seq)
			}
			if !page.HasMore {
				break
			}
			Expect(page.NextBefore).NotTo(BeNil())
			before = page.NextBefore
		}

		Expect(sizes).To(Equal([]int{30, 30, 5}))
		Expect(seqs).To(HaveLen(65))
		Expect(seqs).To(Equal(descendingSeqs(65)))
	})

	It("生成中的轮可以被定稿与追加正文", func(ctx SpecContext) {
		item := newSingleConversation("dev:demo", 3)
		Expect(conversationRepo().CreateConversation(ctx, item)).To(Succeed())
		round, user, reply := newRound(item.ID, "req-1", "第一问")
		_, _, storedReply, err := conversationRepo().CreateRound(ctx, round, user, reply, nil)
		Expect(err).NotTo(HaveOccurred())
		at := time.Now().UTC()

		Expect(conversationRepo().MarkMessageSpeaking(ctx, storedReply.ID, at)).To(Succeed())
		Expect(conversationRepo().AppendMessageText(ctx, storedReply.ID, "先")).To(Succeed())
		Expect(conversationRepo().AppendMessageText(ctx, storedReply.ID, "说一层")).To(Succeed())
		Expect(conversationRepo().FinalizeMessage(ctx, storedReply.ID, conversation.MessageDone)).To(Succeed())
		Expect(conversationRepo().SettleRound(ctx, round.ID, conversation.RoundSettled, 0, at)).To(Succeed())

		items, err := conversationRepo().ListMessages(ctx, item.ID, nil, 10)
		Expect(err).NotTo(HaveOccurred())
		Expect(items).To(HaveLen(2))
		Expect(items[0].Content).To(Equal("先说一层"))
		Expect(items[0].Status).To(Equal(conversation.MessageDone))
		Expect(items[0].FirstTextAt).NotTo(BeNil())
	})

	It("读取在线智者档案，下架后返回下架错误", func(ctx SpecContext) {
		profile, err := conversationSages().OnlineSage(ctx, 3)
		Expect(err).NotTo(HaveOccurred())
		Expect(profile.Name).To(Equal("孔子"))
		Expect(profile.Persona).NotTo(BeEmpty())

		_, err = pool.Exec(ctx, "update sages set status = 'offline' where id = 3")
		Expect(err).NotTo(HaveOccurred())

		_, err = conversationSages().OnlineSage(ctx, 3)
		Expect(errors.Is(err, app.ErrSageOffline)).To(BeTrue())
	})
})

var _ = Describe("群聊存储", func() {
	BeforeEach(func() {
		migrate()
	})

	It("一次定下阵容，并把每位一行的应答占位一起落库", func(ctx SpecContext) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		item := conversation.Conversation{
			ID: app.NewID(), Kind: conversation.KindGroup,
			OwnerType: conversation.OwnerAccount, OwnerKey: "dev:group",
			CreatedAt: now, LastActivityAt: now,
		}
		Expect(conversationRepo().CreateConversation(ctx, item)).To(Succeed())

		seats := councilSeats
		round := conversation.Round{
			ID: app.NewID(), ConversationID: item.ID, RequestID: "req-1",
			Trigger: conversation.TriggerQuestion, UserInput: "一个人怎样才算想清楚？",
			Status: conversation.RoundGenerating, CreatedAt: now, UpdatedAt: now,
		}
		user := conversation.Message{
			ID: app.NewID(), ConversationID: item.ID, RoundID: round.ID,
			Role: conversation.RoleUser, Content: "一个人怎样才算想清楚？",
			Status: conversation.MessageDone, CreatedAt: now,
		}
		replies := make([]conversation.Message, 0, len(seats))
		for index, sageID := range seats {
			seat := index + 1
			replies = append(replies, conversation.Message{
				ID: app.NewID(), ConversationID: item.ID, RoundID: round.ID,
				Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
				Status: conversation.MessageThinking, CreatedAt: now,
			})
		}

		storedRound, storedUser, storedReplies, err := conversationRepo().CreateGroupRound(ctx, round, user, replies, seats, nil)

		Expect(err).NotTo(HaveOccurred())
		Expect(storedRound.Seq).To(Equal(1))
		Expect(storedUser.Seq).To(Equal(1))
		Expect(storedReplies).To(HaveLen(conversation.CouncilSeats))
		for index, reply := range storedReplies {
			Expect(reply.Seq).To(Equal(index + 2))
			Expect(reply.SeatOrder).NotTo(BeNil())
			Expect(*reply.SeatOrder).To(Equal(index + 1))
			Expect(reply.SageID).NotTo(BeNil())
			Expect(*reply.SageID).To(Equal(seats[index]))
		}

		stored, found, err := conversationRepo().GetConversation(ctx, item.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(stored.Seats).To(Equal(seats))

		items, err := conversationRepo().ListMessages(ctx, item.ID, nil, 10)
		Expect(err).NotTo(HaveOccurred())
		Expect(items).To(HaveLen(conversation.CouncilSeats + 1))
		Expect(items[0].SeatOrder).NotTo(BeNil())
		Expect(*items[0].SeatOrder).To(Equal(conversation.CouncilSeats))
	})

	It("每位说完的正文按座位顺序落库，座位号 1..N 且正文非空", func(ctx SpecContext) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		item := conversation.Conversation{
			ID: app.NewID(), Kind: conversation.KindGroup,
			OwnerType: conversation.OwnerAccount, OwnerKey: "dev:group",
			CreatedAt: now, LastActivityAt: now,
		}
		Expect(conversationRepo().CreateConversation(ctx, item)).To(Succeed())

		seats := councilSeats
		round := conversation.Round{
			ID: app.NewID(), ConversationID: item.ID, RequestID: "req-1",
			Trigger: conversation.TriggerQuestion, UserInput: "一个人怎样才算想清楚？",
			Status: conversation.RoundGenerating, CreatedAt: now, UpdatedAt: now,
		}
		user := conversation.Message{
			ID: app.NewID(), ConversationID: item.ID, RoundID: round.ID,
			Role: conversation.RoleUser, Content: "一个人怎样才算想清楚？",
			Status: conversation.MessageDone, CreatedAt: now,
		}
		replies := make([]conversation.Message, 0, len(seats))
		for index, sageID := range seats {
			seat := index + 1
			replies = append(replies, conversation.Message{
				ID: app.NewID(), ConversationID: item.ID, RoundID: round.ID,
				Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
				Status: conversation.MessageThinking, CreatedAt: now,
			})
		}

		_, _, storedReplies, err := conversationRepo().CreateGroupRound(ctx, round, user, replies, seats, nil)
		Expect(err).NotTo(HaveOccurred())

		texts := []string{
			"仁者爱人。", "道可道，非常道。", "我唯一知道的是我一无所知。", "逍遥游。",
			"知行合一。", "求知是人的本性。", "理念论。", "超人哲学。",
		}
		for index, reply := range storedReplies {
			Expect(conversationRepo().MarkMessageSpeaking(ctx, reply.ID, now)).To(Succeed())
			Expect(conversationRepo().AppendMessageText(ctx, reply.ID, texts[index])).To(Succeed())
			Expect(conversationRepo().FinalizeMessage(ctx, reply.ID, conversation.MessageDone)).To(Succeed())
		}

		items, err := conversationRepo().ListMessages(ctx, item.ID, nil, 10)
		Expect(err).NotTo(HaveOccurred())
		Expect(items).To(HaveLen(len(seats) + 1))
		// 列表按消息序号倒序，话题在最末，座位 1 紧挨在它前面。
		for index, sageID := range seats {
			message := items[len(items)-2-index]
			Expect(message.SeatOrder).NotTo(BeNil())
			Expect(*message.SeatOrder).To(Equal(index + 1))
			Expect(message.SageID).NotTo(BeNil())
			Expect(*message.SageID).To(Equal(sageID))
			Expect(message.Content).To(Equal(texts[index]))
			Expect(message.Content).NotTo(BeEmpty())
			Expect(message.Status).To(Equal(conversation.MessageDone))
		}
	})

	It("后续轮沿用已定阵容，消息序号接着递增", func(ctx SpecContext) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		item := conversation.Conversation{
			ID: app.NewID(), Kind: conversation.KindGroup,
			OwnerType: conversation.OwnerAccount, OwnerKey: "dev:group",
			CreatedAt: now, LastActivityAt: now,
		}
		Expect(conversationRepo().CreateConversation(ctx, item)).To(Succeed())

		seats := councilSeats
		build := func(requestID string) (conversation.Round, conversation.Message, []conversation.Message) {
			round := conversation.Round{
				ID: app.NewID(), ConversationID: item.ID, RequestID: requestID,
				Trigger: conversation.TriggerQuestion, UserInput: "话题",
				Status: conversation.RoundGenerating, CreatedAt: now, UpdatedAt: now,
			}
			user := conversation.Message{
				ID: app.NewID(), ConversationID: item.ID, RoundID: round.ID,
				Role: conversation.RoleUser, Content: "话题",
				Status: conversation.MessageDone, CreatedAt: now,
			}
			replies := make([]conversation.Message, 0, len(seats))
			for index, sageID := range seats {
				seat := index + 1
				replies = append(replies, conversation.Message{
					ID: app.NewID(), ConversationID: item.ID, RoundID: round.ID,
					Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
					Status: conversation.MessageThinking, CreatedAt: now,
				})
			}
			return round, user, replies
		}

		firstRound, firstUser, firstReplies := build("req-1")
		_, _, _, err := conversationRepo().CreateGroupRound(ctx, firstRound, firstUser, firstReplies, seats, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(conversationRepo().SettleRound(ctx, firstRound.ID, conversation.RoundSettled, 0, now)).To(Succeed())

		secondRound, secondUser, secondReplies := build("req-2")
		storedSecond, storedSecondUser, storedSecondReplies, err := conversationRepo().CreateGroupRound(ctx, secondRound, secondUser, secondReplies, seats, nil)

		Expect(err).NotTo(HaveOccurred())
		Expect(storedSecond.Seq).To(Equal(2))
		Expect(storedSecondUser.Seq).To(Equal(10))
		Expect(storedSecondReplies[0].Seq).To(Equal(11))
		Expect(storedSecondReplies[2].Seq).To(Equal(13))

		// 最近一轮按序号倒序取：追问与点名靠它拿到上一轮的话题。
		latest, found, err := conversationRepo().LatestRound(ctx, item.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(latest.ID).To(Equal(storedSecond.ID))
		Expect(latest.UserInput).To(Equal("话题"))
	})

	It("列出全部在线智者，含身份与思想", func(ctx SpecContext) {
		profiles, err := conversationSages().OnlineSages(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(profiles).To(HaveLen(54))
		for _, profile := range profiles {
			Expect(profile.Name).NotTo(BeEmpty())
			Expect(profile.Title).NotTo(BeEmpty())
			Expect(profile.Thoughts).NotTo(BeEmpty())
		}
	})
})

var _ = Describe("暂停续轮存储", func() {
	BeforeEach(func() {
		migrate()
	})

	buildGroupRound := func(ctx SpecContext, requestID string) (conversation.Conversation, conversation.Round, []conversation.Message) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		seats := councilSeats
		item := conversation.Conversation{
			ID: app.NewID(), Kind: conversation.KindGroup,
			OwnerType: conversation.OwnerAccount, OwnerKey: "dev:pause",
			CreatedAt: now, LastActivityAt: now,
		}
		ExpectWithOffset(1, conversationRepo().CreateConversation(ctx, item)).To(Succeed())
		round := conversation.Round{
			ID: app.NewID(), ConversationID: item.ID, RequestID: requestID,
			Trigger: conversation.TriggerQuestion, UserInput: "一个人怎样才算想清楚？",
			Status: conversation.RoundGenerating, CreatedAt: now, UpdatedAt: now,
		}
		user := conversation.Message{
			ID: app.NewID(), ConversationID: item.ID, RoundID: round.ID,
			Role: conversation.RoleUser, Content: "一个人怎样才算想清楚？",
			Status: conversation.MessageDone, CreatedAt: now,
		}
		replies := make([]conversation.Message, 0, len(seats))
		for index, sageID := range seats {
			seat := index + 1
			replies = append(replies, conversation.Message{
				ID: app.NewID(), ConversationID: item.ID, RoundID: round.ID,
				Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
				Status: conversation.MessageThinking, CreatedAt: now,
			})
		}
		_, _, storedReplies, err := conversationRepo().CreateGroupRound(ctx, round, user, replies, seats, nil)
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		return item, round, storedReplies
	}

	It("中途中断的轮停在暂停态并记住已计费条数，续写追加同一行", func(ctx SpecContext) {
		item, round, replies := buildGroupRound(ctx, "req-1")
		now := time.Now().UTC().Truncate(time.Millisecond)
		Expect(conversationRepo().MarkMessageSpeaking(ctx, replies[0].ID, now)).To(Succeed())
		Expect(conversationRepo().AppendMessageText(ctx, replies[0].ID, "仁者爱人。")).To(Succeed())
		Expect(conversationRepo().FinalizeMessage(ctx, replies[0].ID, conversation.MessageDone)).To(Succeed())
		Expect(conversationRepo().MarkMessageSpeaking(ctx, replies[1].ID, now)).To(Succeed())
		Expect(conversationRepo().AppendMessageText(ctx, replies[1].ID, "道可")).To(Succeed())
		Expect(conversationRepo().FinalizeMessage(ctx, replies[1].ID, conversation.MessageCut)).To(Succeed())

		Expect(conversationRepo().PauseRound(ctx, round.ID, 1, now)).To(Succeed())

		stored, found, err := conversationRepo().GetRound(ctx, round.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(stored.Status).To(Equal(conversation.RoundPaused))
		Expect(stored.ChargedCount).To(Equal(1))

		items, err := conversationRepo().ListRoundMessages(ctx, round.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(items).To(HaveLen(conversation.CouncilSeats + 1))
		Expect(items[0].Role).To(Equal(conversation.RoleUser))
		Expect(items[1].Status).To(Equal(conversation.MessageDone))
		Expect(items[2].Status).To(Equal(conversation.MessageCut))
		Expect(items[2].Content).To(Equal("道可"))
		Expect(items[3].Status).To(Equal(conversation.MessageThinking))

		// 恢复后续写接在同一行，座位与消息总数都不变。
		Expect(conversationRepo().ResumeRound(ctx, round.ID, replies[1].ID, now)).To(Succeed())
		Expect(conversationRepo().AppendMessageText(ctx, replies[1].ID, "道，非常道。")).To(Succeed())
		Expect(conversationRepo().FinalizeMessage(ctx, replies[1].ID, conversation.MessageDone)).To(Succeed())
		Expect(conversationRepo().AppendMessageText(ctx, replies[2].ID, "我唯一知道的是我一无所知。")).To(Succeed())
		Expect(conversationRepo().FinalizeMessage(ctx, replies[2].ID, conversation.MessageDone)).To(Succeed())
		// 两条应答的计费流水已经落库；结清时按流水条数回填，传入的内存计数 0 不作数。
		for _, messageID := range []string{replies[1].ID, replies[2].ID} {
			_, err := pool.Exec(ctx,
				"insert into ledger_entries (id, kind, amount_fish, ref_type, ref_id, idempotency_key, created_at) "+
					"values ($1, 'charge', -40, 'round', $2, $3, $4)",
				app.NewID(), round.ID, messageID, now,
			)
			Expect(err).NotTo(HaveOccurred())
		}
		Expect(conversationRepo().SettleRound(ctx, round.ID, conversation.RoundSettled, 0, now)).To(Succeed())

		reopened, found, err := conversationRepo().GetRound(ctx, round.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(reopened.Status).To(Equal(conversation.RoundSettled))
		Expect(reopened.ChargedCount).To(Equal(2))

		continued, found, err := conversationRepo().GetMessage(ctx, replies[1].ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(continued.Content).To(Equal("道可道，非常道。"))
		Expect(continued.Status).To(Equal(conversation.MessageDone))

		all, err := conversationRepo().ListMessages(ctx, item.ID, nil, 10)
		Expect(err).NotTo(HaveOccurred())
		Expect(all).To(HaveLen(conversation.CouncilSeats + 1))
		storedConversation, found, err := conversationRepo().GetConversation(ctx, item.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(storedConversation.Seats).To(Equal(councilSeats))
	})

	It("另起话题时把暂停轮提前终止并保留已写内容", func(ctx SpecContext) {
		_, round, replies := buildGroupRound(ctx, "req-1")
		now := time.Now().UTC().Truncate(time.Millisecond)
		Expect(conversationRepo().AppendMessageText(ctx, replies[1].ID, "道可")).To(Succeed())
		Expect(conversationRepo().FinalizeMessage(ctx, replies[1].ID, conversation.MessageCut)).To(Succeed())
		Expect(conversationRepo().PauseRound(ctx, round.ID, 1, now)).To(Succeed())
		Expect(conversationRepo().ReopenRound(ctx, round.ID, now)).To(Succeed())

		stored, found, err := conversationRepo().GetRound(ctx, round.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(stored.Status).To(Equal(conversation.RoundGenerating))
		Expect(conversationRepo().PauseRound(ctx, round.ID, 2, now)).To(Succeed())
		Expect(conversationRepo().ReclaimStaleRounds(
			ctx, round.ConversationID, now.Add(-120*time.Second), now,
		)).To(Succeed())

		halted, found, err := conversationRepo().GetRound(ctx, round.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(halted.Status).To(Equal(conversation.RoundHalted))
		Expect(halted.ChargedCount).To(Equal(2))
		Expect(halted.SettledAt).NotTo(BeNil())

		cut, found, err := conversationRepo().GetMessage(ctx, replies[1].ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(cut.Content).To(Equal("道可"))
		Expect(cut.Status).To(Equal(conversation.MessageCut))
		unstarted, found, err := conversationRepo().GetMessage(ctx, replies[2].ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(unstarted.Status).To(Equal(conversation.MessageCut))
	})

	It("超时的生成中轮被回收成提前终止，未定稿应答定稿为中断，随后可以开新轮", func(ctx SpecContext) {
		item, round, replies := buildGroupRound(ctx, "req-stale")
		now := time.Now().UTC().Truncate(time.Millisecond)
		_, err := pool.Exec(ctx, "update rounds set updated_at = $2 where id = $1", round.ID, now.Add(-3*time.Minute))
		Expect(err).NotTo(HaveOccurred())

		Expect(conversationRepo().ReclaimStaleRounds(
			ctx, round.ConversationID, now.Add(-120*time.Second), now,
		)).To(Succeed())

		halted, found, err := conversationRepo().GetRound(ctx, round.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(halted.Status).To(Equal(conversation.RoundHalted))
		Expect(halted.SettledAt).NotTo(BeNil())
		for _, reply := range replies {
			item, found, err := conversationRepo().GetMessage(ctx, reply.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(found).To(BeTrue())
			Expect(item.Status).To(Equal(conversation.MessageCut))
		}

		// 回收后同一会话可以再开新轮，不会再撞生成中唯一索引。
		nextNow := now
		next := conversation.Round{
			ID: app.NewID(), ConversationID: item.ID, RequestID: "req-after-stale",
			Trigger: conversation.TriggerQuestion, UserInput: "换一个话题",
			Status: conversation.RoundGenerating, CreatedAt: nextNow, UpdatedAt: nextNow,
		}
		user := conversation.Message{
			ID: app.NewID(), ConversationID: item.ID, RoundID: next.ID,
			Role: conversation.RoleUser, Content: "换一个话题",
			Status: conversation.MessageDone, CreatedAt: nextNow,
		}
		sageID := 3
		seat := 1
		reply := conversation.Message{
			ID: app.NewID(), ConversationID: item.ID, RoundID: next.ID,
			Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
			Status: conversation.MessageThinking, CreatedAt: nextNow,
		}
		_, _, _, err = conversationRepo().CreateRound(ctx, next, user, reply, nil)
		Expect(err).NotTo(HaveOccurred())
	})

	It("未超时的生成中轮不回收", func(ctx SpecContext) {
		_, round, replies := buildGroupRound(ctx, "req-live")
		now := time.Now().UTC().Truncate(time.Millisecond)
		_, err := pool.Exec(ctx, "update rounds set updated_at = $2 where id = $1", round.ID, now.Add(-30*time.Second))
		Expect(err).NotTo(HaveOccurred())

		Expect(conversationRepo().ReclaimStaleRounds(
			ctx, round.ConversationID, now.Add(-120*time.Second), now,
		)).To(Succeed())

		stored, found, err := conversationRepo().GetRound(ctx, round.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(stored.Status).To(Equal(conversation.RoundGenerating))
		item, found, err := conversationRepo().GetMessage(ctx, replies[0].ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(item.Status).To(Equal(conversation.MessageThinking))
	})

	It("生成中定时刷新 updated_at", func(ctx SpecContext) {
		_, round, _ := buildGroupRound(ctx, "req-touch")
		old := time.Now().UTC().Truncate(time.Millisecond).Add(-time.Minute)
		_, err := pool.Exec(ctx, "update rounds set updated_at = $2 where id = $1", round.ID, old)
		Expect(err).NotTo(HaveOccurred())
		now := time.Now().UTC().Truncate(time.Millisecond)

		Expect(conversationRepo().TouchRound(ctx, round.ID, now)).To(Succeed())

		stored, found, err := conversationRepo().GetRound(ctx, round.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(stored.UpdatedAt.Equal(now)).To(BeTrue())
	})

	It("结清或暂停之后迟到的写回被状态守卫拒绝", func(ctx SpecContext) {
		_, round, _ := buildGroupRound(ctx, "req-guard")
		now := time.Now().UTC().Truncate(time.Millisecond)
		Expect(conversationRepo().SettleRound(ctx, round.ID, conversation.RoundSettled, 0, now)).To(Succeed())

		Expect(conversationRepo().PauseRound(ctx, round.ID, 0, now)).To(MatchError(app.ErrRoundStateConflict))
		Expect(conversationRepo().SettleRound(ctx, round.ID, conversation.RoundSettled, 0, now)).
			To(MatchError(app.ErrRoundStateConflict))

		stored, found, err := conversationRepo().GetRound(ctx, round.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(stored.Status).To(Equal(conversation.RoundSettled))
	})
})
