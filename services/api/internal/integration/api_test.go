package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/adapter/llm/fake"
	conversationapp "lunyu/internal/app/conversation"
)

// seatTexts 按座位号把事件流里的正文拼起来。
func seatTexts(events []sseEvent) map[int]string {
	seatOf := map[string]int{}
	texts := map[int]string{}
	for _, event := range events {
		switch event.name {
		case "seat_start":
			messageID, _ := event.data["messageId"].(string)
			seat, _ := event.data["seat"].(float64)
			seatOf[messageID] = int(seat)
		case "delta":
			messageID, _ := event.data["messageId"].(string)
			text, _ := event.data["text"].(string)
			texts[seatOf[messageID]] += text
		}
	}
	return texts
}

// seatIDs 取阵容事件里的智者标识，按座位顺序。
func seatIDs(events []sseEvent) []int {
	payload, ok := firstEvent(events, "seats")
	Expect(ok).To(BeTrue())
	raw, err := json.Marshal(payload["seats"])
	Expect(err).NotTo(HaveOccurred())
	var seats []struct {
		Seat   int `json:"seat"`
		SageID int `json:"sageId"`
	}
	Expect(json.Unmarshal(raw, &seats)).To(Succeed())
	ids := make([]int, 0, len(seats))
	for _, seat := range seats {
		ids = append(ids, seat.SageID)
	}
	return ids
}

var _ = Describe("GET /api/v1/sages", func() {
	It("目录接口一次返回 54 位上架智者", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()

		status, raw := request(http.MethodGet, s.url+"/api/v1/sages", nil, nil)

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			Total int `json:"total"`
			Items []struct {
				ID            int      `json:"id"`
				Name          string   `json:"name"`
				Title         string   `json:"title"`
				SeaGroup      string   `json:"seaGroup"`
				CharacterType string   `json:"characterType"`
				LifeLabel     string   `json:"lifeLabel"`
				PortraitURL   string   `json:"portraitUrl"`
				Welcome       string   `json:"welcome"`
				Questions     []string `json:"questions"`
				Status        string   `json:"status"`
			} `json:"items"`
		}
		decodeInto(raw, &body)
		Expect(body.Total).To(Equal(54))
		Expect(body.Items).To(HaveLen(54))
		Expect(body.Items[0].ID).To(Equal(4))
		Expect(body.Items[0].SeaGroup).To(Equal("human_sages"))
		Expect(body.Items[0].CharacterType).To(Equal("human"))
		Expect(body.Items[0].Name).NotTo(BeEmpty())
		Expect(body.Items[0].Title).NotTo(BeEmpty())
		Expect(body.Items[0].LifeLabel).NotTo(BeEmpty())
		Expect(body.Items[0].PortraitURL).NotTo(BeEmpty())
		Expect(body.Items[0].Welcome).NotTo(BeEmpty())
		Expect(body.Items[0].Questions).To(HaveLen(3))
		Expect(body.Items[0].Status).To(Equal("online"))
	})

	It("下架的智者不出现在目录里", func() {
		_, err := pool.Exec(context.Background(), "update sages set status = 'offline' where id = 3")
		Expect(err).NotTo(HaveOccurred())
		s := newStack(fake.Config{})
		defer s.server.Close()

		status, raw := request(http.MethodGet, s.url+"/api/v1/sages", nil, nil)

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			Total int `json:"total"`
			Items []struct {
				ID int `json:"id"`
			} `json:"items"`
		}
		decodeInto(raw, &body)
		Expect(body.Total).To(Equal(53))
		for _, item := range body.Items {
			Expect(item.ID).NotTo(Equal(3))
		}
	})
})

var _ = Describe("POST /api/v1/conversations", func() {
	It("私聊建会话返回会话标识与类型", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-single")

		status, raw := request(http.MethodPost, s.url+"/api/v1/conversations",
			map[string]any{"kind": "single", "sageId": 3}, accountHeaders("ref-single"))

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			ConversationID string `json:"conversationId"`
			Kind           string `json:"kind"`
			Created        bool   `json:"created"`
		}
		decodeInto(raw, &body)
		Expect(body.ConversationID).NotTo(BeEmpty())
		Expect(body.Kind).To(Equal("single"))
		Expect(body.Created).To(BeTrue())
		Expect(scalarString("select kind from conversations where id = $1", body.ConversationID)).
			To(Equal("single"))
	})

	It("再次进入同一位智者的私聊取回同一条会话", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-again")
		first := openSingle(s, "ref-again", 3)

		status, raw := request(http.MethodPost, s.url+"/api/v1/conversations",
			map[string]any{"kind": "single", "sageId": 3}, accountHeaders("ref-again"))

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			ConversationID string `json:"conversationId"`
			Created        bool   `json:"created"`
		}
		decodeInto(raw, &body)
		Expect(body.ConversationID).To(Equal(first))
		Expect(body.Created).To(BeFalse())
		Expect(scalarInt("select count(*) from conversations")).To(Equal(1))
	})

	It("对已下架的智者建会话返回 404", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-offline")
		_, err := pool.Exec(context.Background(), "update sages set status = 'offline' where id = 3")
		Expect(err).NotTo(HaveOccurred())

		status, raw := request(http.MethodPost, s.url+"/api/v1/conversations",
			map[string]any{"kind": "single", "sageId": 3}, accountHeaders("ref-offline"))

		Expect(status).To(Equal(http.StatusNotFound))
		Expect(errorCode(raw)).To(Equal("SAGE_OFFLINE"))
		Expect(scalarInt("select count(*) from conversations")).To(Equal(0))
	})

	It("群聊建会话不写阵容", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-group")

		status, raw := request(http.MethodPost, s.url+"/api/v1/conversations",
			map[string]any{"kind": "group"}, accountHeaders("ref-group"))

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			ConversationID string `json:"conversationId"`
			Created        bool   `json:"created"`
		}
		decodeInto(raw, &body)
		Expect(body.Created).To(BeTrue())
		Expect(scalarInt("select count(*) from conversations where seats is null")).To(Equal(1))
	})
})

var _ = Describe("POST /api/v1/conversations/{id}/rounds 私聊", func() {
	It("开轮的事件顺序是 ack、delta、seat_done、round_settled", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-order")
		conversation := openSingle(s, "ref-order", 3)

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("order"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-order"))

		Expect(status).To(Equal(http.StatusOK))
		names := eventNames(parseEvents(string(raw)))
		Expect(names[0]).To(Equal("ack"))
		Expect(names[len(names)-1]).To(Equal("round_settled"))
		Expect(names).To(ContainElement("delta"))
		Expect(names).To(ContainElement("seat_done"))
		// 首字之前不报 seat_start，私聊没有座位广播。
		Expect(names).NotTo(ContainElement("seat_start"))
	})

	It("首个字到达后写一条计费流水并扣 40 鱼元", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-charge")
		conversation := openSingle(s, "ref-charge", 3)

		status, _ := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("charge"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-charge"))
		Expect(status).To(Equal(http.StatusOK))

		Expect(scalarInt("select count(*) from ledger_entries where kind = 'charge'")).To(Equal(1))
		Expect(scalarInt("select amount_fish from ledger_entries where kind = 'charge'")).To(Equal(-40))
		Expect(scalarString("select ref_type from ledger_entries where kind = 'charge'")).To(Equal("round"))
		Expect(scalarInt64("select balance_fish from wallets")).To(Equal(int64(9960)))
		Expect(scalarInt("select charged_count from rounds")).To(Equal(1))
		Expect(scalarString("select status from rounds")).To(Equal("settled"))
		Expect(scalarTime("select settled_at from rounds")).NotTo(BeNil())
		Expect(scalarString("select status from messages where role = 'sage'")).To(Equal("done"))
		Expect(scalarTime("select first_text_at from messages where role = 'sage'")).NotTo(BeNil())
	})

	It("轮末下发的余额与库里余额一致", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-settle")
		conversation := openSingle(s, "ref-settle", 3)

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("settle"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-settle"))
		Expect(status).To(Equal(http.StatusOK))

		payload, ok := firstEvent(parseEvents(string(raw)), "round_settled")
		Expect(ok).To(BeTrue())
		Expect(payload["status"]).To(Equal("settled"))
		Expect(payload["chargedCount"]).To(BeEquivalentTo(1))
		Expect(payload["balanceFish"]).To(BeEquivalentTo(9960))
	})

	It("输入超过 1000 字按上限截断落库", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-long")
		conversation := openSingle(s, "ref-long", 3)
		long := strings.Repeat("问", 1050)

		status, _ := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("long"), "input": long, "trigger": "question"},
			accountHeaders("ref-long"))

		Expect(status).To(Equal(http.StatusOK))
		Expect([]rune(scalarString("select user_input from rounds"))).To(HaveLen(1000))
		Expect([]rune(scalarString("select content from messages where role = 'user'"))).To(HaveLen(1000))
	})

	It("同一个 requestId 再次提交返回 409", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-dup")
		conversation := openSingle(s, "ref-dup", 3)
		identifier := requestID("dup")
		body := map[string]any{"requestId": identifier, "input": "怎么开始", "trigger": "question"}

		status, _ := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds", body, accountHeaders("ref-dup"))
		Expect(status).To(Equal(http.StatusOK))

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds", body, accountHeaders("ref-dup"))
		Expect(status).To(Equal(http.StatusConflict))
		Expect(errorCode(raw)).To(Equal("ROUND_IN_PROGRESS"))
		Expect(scalarInt("select count(*) from rounds")).To(Equal(1))
	})

	It("余额不足一条时开轮被拒且不建轮", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-poor")
		conversation := openSingle(s, "ref-poor", 3)
		_, err := pool.Exec(context.Background(), "update wallets set balance_fish = 20")
		Expect(err).NotTo(HaveOccurred())

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("poor"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-poor"))

		Expect(status).To(Equal(http.StatusConflict))
		Expect(errorCode(raw)).To(Equal("QUOTA_INSUFFICIENT"))
		Expect(scalarInt("select count(*) from rounds")).To(Equal(0))
		Expect(scalarInt64("select balance_fish from wallets")).To(Equal(int64(20)))
	})

	It("资料没补齐的账号开轮被拒", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		status, _ := request(http.MethodGet, s.url+"/api/v1/me", nil, accountHeaders("ref-noprofile"))
		Expect(status).To(Equal(http.StatusOK))
		conversation := openSingle(s, "ref-noprofile", 3)

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("noprofile"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-noprofile"))

		Expect(status).To(Equal(http.StatusForbidden))
		Expect(errorCode(raw)).To(Equal("PROFILE_INCOMPLETE"))
		Expect(scalarInt("select count(*) from rounds")).To(Equal(0))
	})

	It("没带凭证的请求返回 401", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()

		status, raw := request(http.MethodGet, s.url+"/api/v1/me", nil, nil)

		Expect(status).To(Equal(http.StatusUnauthorized))
		Expect(errorCode(raw)).To(Equal("UNAUTHENTICATED"))
	})

	It("别人的会话取不到", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-owner")
		login(s, "ref-other")
		conversation := openSingle(s, "ref-owner", 3)

		status, raw := request(http.MethodGet,
			s.url+"/api/v1/conversations/"+conversation+"/messages", nil, accountHeaders("ref-other"))

		Expect(status).To(Equal(http.StatusNotFound))
		Expect(errorCode(raw)).To(Equal("CONVERSATION_NOT_FOUND"))
	})
})

var _ = Describe("上游没送来首字", func() {
	It("该条不计费", func() {
		s := newStack(fake.Config{Empty: true})
		defer s.server.Close()
		login(s, "ref-empty")
		conversation := openSingle(s, "ref-empty", 3)

		status, _ := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("empty"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-empty"))
		Expect(status).To(Equal(http.StatusOK))

		Expect(scalarInt("select count(*) from ledger_entries where kind = 'charge'")).To(Equal(0))
		Expect(scalarInt64("select balance_fish from wallets")).To(Equal(int64(10000)))
		Expect(scalarString("select status from messages where role = 'sage'")).To(Equal("cut"))
		Expect(scalarTime("select first_text_at from messages where role = 'sage'")).To(BeNil())
	})

	It("轮停在暂停", func() {
		s := newStack(fake.Config{Empty: true})
		defer s.server.Close()
		login(s, "ref-paused")
		conversation := openSingle(s, "ref-paused", 3)

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("paused"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-paused"))
		Expect(status).To(Equal(http.StatusOK))

		Expect(scalarString("select status from rounds")).To(Equal("paused"))
		Expect(scalarTime("select settled_at from rounds")).To(BeNil())
		events := parseEvents(string(raw))
		names := eventNames(events)
		Expect(names).To(ContainElement("error"))
		Expect(names).To(ContainElement("round_paused"))
		// 暂停以 round_paused 声明，位置在 seat_done(cut) 之后、流结束之前。
		expectOrder(names, "seat_done", "round_paused")
		expectOrder(names, "round_paused", "error")
		paused, ok := firstEvent(events, "round_paused")
		Expect(ok).To(BeTrue())
		Expect(paused["roundId"]).To(Equal(scalarString("select id from rounds")))
		Expect(paused["messageId"]).To(Equal(scalarString("select id from messages where role = 'sage'")))
	})

	It("重试不新增应答也不写计费流水", func() {
		s := newStack(fake.Config{Empty: true})
		defer s.server.Close()
		login(s, "ref-retry")
		conversation := openSingle(s, "ref-retry", 3)
		status, _ := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("retry"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-retry"))
		Expect(status).To(Equal(http.StatusOK))
		messageID := scalarString("select id from messages where role = 'sage'")
		roundID := scalarString("select id from rounds")

		status, _ = request(http.MethodPost,
			s.url+"/api/v1/rounds/"+roundID+"/continue",
			map[string]any{"action": "retry", "messageId": messageID}, accountHeaders("ref-retry"))

		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarInt("select count(*) from messages")).To(Equal(2))
		Expect(scalarInt("select count(*) from ledger_entries where kind = 'charge'")).To(Equal(0))
		Expect(scalarInt64("select balance_fish from wallets")).To(Equal(int64(10000)))
		Expect(scalarString("select status from rounds")).To(Equal("settled"))
		Expect(scalarString("select status from messages where role = 'sage'")).To(Equal("done"))
	})
})

var _ = Describe("首字之后中断", func() {
	It("已出首字的应答照计一条，余额已扣", func() {
		s := newStack(fake.Config{CutAfterChars: 12})
		defer s.server.Close()
		login(s, "ref-cut")
		conversation := openSingle(s, "ref-cut", 3)

		status, _ := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("cut"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-cut"))

		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarInt("select count(*) from ledger_entries where kind = 'charge'")).To(Equal(1))
		Expect(scalarInt64("select balance_fish from wallets")).To(Equal(int64(9960)))
		Expect(scalarString("select status from messages where role = 'sage'")).To(Equal("cut"))
		Expect(scalarTime("select first_text_at from messages where role = 'sage'")).NotTo(BeNil())
		Expect(scalarString("select status from rounds")).To(Equal("paused"))
	})

	It("重试把正文接在同一行后面，且不再计费", func() {
		s := newStack(fake.Config{CutAfterChars: 12})
		defer s.server.Close()
		login(s, "ref-continue")
		conversation := openSingle(s, "ref-continue", 3)
		status, _ := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("continue"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-continue"))
		Expect(status).To(Equal(http.StatusOK))
		messageID := scalarString("select id from messages where role = 'sage'")
		roundID := scalarString("select id from rounds")
		written := scalarString("select content from messages where role = 'sage'")
		Expect(written).NotTo(BeEmpty())

		status, _ = request(http.MethodPost,
			s.url+"/api/v1/rounds/"+roundID+"/continue",
			map[string]any{"action": "retry", "messageId": messageID}, accountHeaders("ref-continue"))

		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarInt("select count(*) from messages")).To(Equal(2))
		Expect(scalarString("select content from messages where role = 'sage'")).To(HavePrefix(written))
		Expect(scalarInt("select count(*) from ledger_entries where kind = 'charge'")).To(Equal(1))
		Expect(scalarInt64("select balance_fish from wallets")).To(Equal(int64(9960)))
		Expect(scalarString("select status from rounds")).To(Equal("settled"))
		Expect(scalarString("select status from messages where role = 'sage'")).To(Equal("done"))
	})
})

var _ = Describe("群聊", func() {
	It("开一场后阵容落在会话上，固定八席", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-roster")
		conversation := openGroup(s, "ref-roster")

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("roster"), "input": "怎么做事", "trigger": "question"},
			accountHeaders("ref-roster"))
		Expect(status).To(Equal(http.StatusOK))

		ids := seatIDs(parseEvents(string(raw)))
		Expect(ids).NotTo(BeEmpty())
		Expect(ids).To(HaveLen(8))
		stored := scalarString("select array_to_string(seats, ',') from conversations")
		Expect(stored).To(Equal(strings.Trim(strings.Join(intsToStrings(ids), ","), ",")))
	})

	It("席位按顺序逐位应答，每位一条流水", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-seats")
		conversation := openGroup(s, "ref-seats")

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("seats"), "input": "怎么做事", "trigger": "question"},
			accountHeaders("ref-seats"))
		Expect(status).To(Equal(http.StatusOK))
		events := parseEvents(string(raw))
		seats := seatIDs(events)

		Expect(scalarInt("select count(*) from messages where role = 'sage'")).To(Equal(len(seats)))
		Expect(scalarInt("select count(*) from ledger_entries where kind = 'charge'")).To(Equal(len(seats)))
		Expect(scalarInt64("select balance_fish from wallets")).To(Equal(int64(10000 - 40*len(seats))))
		Expect(scalarInt("select charged_count from rounds")).To(Equal(len(seats)))
		Expect(scalarInt("select seat_order from messages where seat_order = 1")).To(Equal(1))
	})

	It("后一位的上下文带着前一位的正文", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-context")
		conversation := openGroup(s, "ref-context")

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("context"), "input": "怎么做事", "trigger": "question"},
			accountHeaders("ref-context"))
		Expect(status).To(Equal(http.StatusOK))
		texts := seatTexts(parseEvents(string(raw)))

		// 第一位没有前文可带；从第二位起，句子里带着前面各位的正文。
		Expect(texts[1]).NotTo(ContainSubstring("前面说到："))
		Expect(texts[2]).To(ContainSubstring("前面说到："))
		Expect(texts[3]).To(ContainSubstring("前面说到："))
	})

	It("匹配不出一位时返回 422 且不建轮", func() {
		s := newStack(fake.Config{MatchEmpty: true})
		defer s.server.Close()
		login(s, "ref-nomatch")
		_, err := pool.Exec(context.Background(), "update sages set status = 'offline' where sea_group = 'future'")
		Expect(err).NotTo(HaveOccurred())
		conversation := openGroup(s, "ref-nomatch")

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("nomatch"), "input": "怎么做事", "trigger": "question"},
			accountHeaders("ref-nomatch"))

		Expect(status).To(Equal(http.StatusUnprocessableEntity))
		Expect(errorCode(raw)).To(Equal("MATCH_EMPTY"))
		Expect(scalarInt("select count(*) from rounds")).To(Equal(0))
		Expect(scalarInt("select count(*) from messages")).To(Equal(0))
	})

	It("点名只让被点的一位应答，阵容不变", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-mention")
		conversation := openGroup(s, "ref-mention")
		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("mention-base"), "input": "怎么做事", "trigger": "question"},
			accountHeaders("ref-mention"))
		Expect(status).To(Equal(http.StatusOK))
		ids := seatIDs(parseEvents(string(raw)))
		roster := scalarString("select array_to_string(seats, ',') from conversations")

		status, _ = request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{
				"requestId": requestID("mention"), "input": "再问一句",
				"trigger": "mention", "mentionSageId": ids[0],
			},
			accountHeaders("ref-mention"))

		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarInt(
			"select count(*) from messages where role = 'sage' and round_id = (select id from rounds where trigger = 'mention')",
		)).To(Equal(1))
		Expect(scalarString("select array_to_string(seats, ',') from conversations")).To(Equal(roster))
		Expect(scalarString("select trigger from rounds order by seq desc limit 1")).To(Equal("mention"))
	})

	It("追问沿用当轮阵容并另起一轮", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-followup")
		conversation := openGroup(s, "ref-followup")
		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("followup-base"), "input": "怎么做事", "trigger": "question"},
			accountHeaders("ref-followup"))
		Expect(status).To(Equal(http.StatusOK))
		seats := len(seatIDs(parseEvents(string(raw))))
		roster := scalarString("select array_to_string(seats, ',') from conversations")

		status, _ = request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("followup"), "input": "再问一句", "trigger": "followup"},
			accountHeaders("ref-followup"))

		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarInt("select count(*) from rounds")).To(Equal(2))
		Expect(scalarInt("select count(*) from messages where role = 'sage'")).To(Equal(2 * seats))
		Expect(scalarString("select array_to_string(seats, ',') from conversations")).To(Equal(roster))
		Expect(scalarString("select trigger from rounds order by seq desc limit 1")).To(Equal("followup"))
	})
})

var _ = Describe("游客次数", func() {
	It("游客开一场群聊只扣一次次数", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		headers := guestHeaders("device-roster", "10.20.30.40")
		status, raw := request(http.MethodPost, s.url+"/api/v1/conversations",
			map[string]any{"kind": "group"}, headers)
		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			ConversationID string `json:"conversationId"`
		}
		decodeInto(raw, &body)

		status, _ = request(http.MethodPost,
			s.url+"/api/v1/conversations/"+body.ConversationID+"/rounds",
			map[string]any{"requestId": requestID("guest"), "input": "怎么做事", "trigger": "question"},
			headers)

		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarInt("select free_used from guest_devices where device_id = 'device-roster'")).
			To(Equal(1))
		Expect(scalarInt("select free_used from guest_ip_usage where ip = '10.20.30.40'::inet")).
			To(Equal(1))
	})

	It("游客次数用尽后开轮被拒且不建轮", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		headers := guestHeaders("device-exhausted", "10.20.30.41")
		status, raw := request(http.MethodPost, s.url+"/api/v1/conversations",
			map[string]any{"kind": "group"}, headers)
		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			ConversationID string `json:"conversationId"`
		}
		decodeInto(raw, &body)
		for index := 0; index < 3; index++ {
			status, _ = request(http.MethodPost,
				s.url+"/api/v1/conversations/"+body.ConversationID+"/rounds",
				map[string]any{
					"requestId": requestID(fmt.Sprintf("guest-%d", index)),
					"input":     "怎么做事", "trigger": "question",
				},
				headers)
			Expect(status).To(Equal(http.StatusOK))
		}

		status, raw = request(http.MethodPost,
			s.url+"/api/v1/conversations/"+body.ConversationID+"/rounds",
			map[string]any{"requestId": requestID("guest-last"), "input": "怎么做事", "trigger": "question"},
			headers)

		Expect(status).To(Equal(http.StatusTooManyRequests))
		Expect(errorCode(raw)).To(Equal("GUEST_EXHAUSTED"))
		Expect(scalarInt("select count(*) from rounds")).To(Equal(3))
	})

	It("提题与追问共用同一份次数", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		headers := guestHeaders("device-shared", "10.20.30.45")
		status, raw := request(http.MethodPost, s.url+"/api/v1/conversations",
			map[string]any{"kind": "group"}, headers)
		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			ConversationID string `json:"conversationId"`
		}
		decodeInto(raw, &body)

		status, _ = request(http.MethodPost,
			s.url+"/api/v1/conversations/"+body.ConversationID+"/rounds",
			map[string]any{"requestId": requestID("shared-topic"), "input": "怎么做事", "trigger": "question"},
			headers)
		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarInt("select free_used from guest_devices where device_id = 'device-shared'")).
			To(Equal(1))

		status, _ = request(http.MethodPost,
			s.url+"/api/v1/conversations/"+body.ConversationID+"/rounds",
			map[string]any{"requestId": requestID("shared-followup"), "input": "再问一句", "trigger": "followup"},
			headers)
		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarInt("select free_used from guest_devices where device_id = 'device-shared'")).
			To(Equal(2))

		status, _ = request(http.MethodPost,
			s.url+"/api/v1/conversations/"+body.ConversationID+"/rounds",
			map[string]any{"requestId": requestID("shared-third"), "input": "第三问", "trigger": "followup"},
			headers)
		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarInt("select free_used from guest_devices where device_id = 'device-shared'")).
			To(Equal(3))

		status, raw = request(http.MethodPost,
			s.url+"/api/v1/conversations/"+body.ConversationID+"/rounds",
			map[string]any{"requestId": requestID("shared-fourth"), "input": "第四问", "trigger": "followup"},
			headers)

		Expect(status).To(Equal(http.StatusTooManyRequests))
		Expect(errorCode(raw)).To(Equal("GUEST_EXHAUSTED"))
		Expect(scalarInt("select count(*) from rounds")).To(Equal(3))
	})

	It("游客读到自己还剩几次", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		headers := guestHeaders("device-remaining", "10.20.30.42")

		status, raw := request(http.MethodGet, s.url+"/api/v1/me", nil, headers)

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			Authed         bool   `json:"authed"`
			BalanceFish    *int64 `json:"balanceFish"`
			GuestRemaining *int   `json:"guestRemaining"`
		}
		decodeInto(raw, &body)
		Expect(body.Authed).To(BeFalse())
		Expect(body.BalanceFish).To(BeNil())
		Expect(body.GuestRemaining).NotTo(BeNil())
		Expect(*body.GuestRemaining).To(Equal(3))
	})
})

var _ = Describe("GET /api/v1/conversations/{id}/messages", func() {
	It("历史按 seq 倒序返回一页并给出 nextBefore", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-history")
		conversation := openSingle(s, "ref-history", 4)
		seedHistory(conversation, 40)

		status, raw := request(http.MethodGet,
			s.url+"/api/v1/conversations/"+conversation+"/messages?limit=30", nil, accountHeaders("ref-history"))

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			Items []struct {
				Seq     int    `json:"seq"`
				Content string `json:"content"`
			} `json:"items"`
			NextBefore *int `json:"nextBefore"`
			HasMore    bool `json:"hasMore"`
		}
		decodeInto(raw, &body)
		Expect(body.Items).To(HaveLen(30))
		Expect(body.Items[0].Seq).To(Equal(40))
		Expect(body.Items[29].Seq).To(Equal(11))
		Expect(body.NextBefore).NotTo(BeNil())
		Expect(*body.NextBefore).To(Equal(11))
		Expect(body.HasMore).To(BeTrue())
	})

	It("limit 不是正整数时返回 400", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-limit")
		conversation := openSingle(s, "ref-limit", 3)

		status, raw := request(http.MethodGet,
			s.url+"/api/v1/conversations/"+conversation+"/messages?limit=abc", nil, accountHeaders("ref-limit"))

		Expect(status).To(Equal(http.StatusBadRequest))
		Expect(errorCode(raw)).To(Equal("INVALID_INPUT"))
	})
})

var _ = Describe("GET /api/v1/me 与资料", func() {
	It("账号第一次登录拿到初始额度", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()

		status, raw := request(http.MethodGet, s.url+"/api/v1/me", nil, accountHeaders("ref-me"))

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			Authed           bool   `json:"authed"`
			BalanceFish      *int64 `json:"balanceFish"`
			GuestRemaining   *int   `json:"guestRemaining"`
			ProfileCompleted bool   `json:"profileCompleted"`
		}
		decodeInto(raw, &body)
		Expect(body.Authed).To(BeTrue())
		Expect(body.BalanceFish).NotTo(BeNil())
		Expect(*body.BalanceFish).To(Equal(int64(10000)))
		Expect(body.GuestRemaining).To(BeNil())
		Expect(body.ProfileCompleted).To(BeFalse())
		Expect(scalarInt("select count(*) from accounts")).To(Equal(1))
		Expect(scalarInt("select count(*) from ledger_entries where kind = 'grant_initial'")).To(Equal(1))
	})

	It("昵称超过 12 字返回 400", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()

		status, raw := request(http.MethodPost, s.url+"/api/v1/me/profile",
			map[string]string{"nick": strings.Repeat("长", 13), "avatarMark": "鱼"},
			accountHeaders("ref-longnick"))

		Expect(status).To(Equal(http.StatusBadRequest))
		Expect(errorCode(raw)).To(Equal("INVALID_PROFILE"))
	})

	It("补齐资料后初始额度只发一次", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		status, raw := request(http.MethodPost, s.url+"/api/v1/me/profile",
			map[string]string{"nick": "测试者", "avatarMark": "鱼"}, accountHeaders("ref-profile"))
		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			ProfileCompleted bool `json:"profileCompleted"`
		}
		decodeInto(raw, &body)
		Expect(body.ProfileCompleted).To(BeTrue())

		Expect(scalarString("select nick from accounts")).To(Equal("测试者"))
		Expect(scalarString("select avatar_mark from accounts")).To(Equal("鱼"))
		Expect(scalarTime("select profile_completed_at from accounts")).NotTo(BeNil())
		Expect(scalarInt("select count(*) from ledger_entries where kind = 'grant_initial'")).To(Equal(1))
		Expect(scalarInt64("select balance_fish from wallets")).To(Equal(int64(10000)))
	})
})

var _ = Describe("POST /api/v1/me/claim-guest", func() {
	It("登录后游客会话改挂到账号", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		headers := guestHeaders("device-claim", "10.20.30.43")
		status, raw := request(http.MethodPost, s.url+"/api/v1/conversations",
			map[string]any{"kind": "single", "sageId": 3}, headers)
		Expect(status).To(Equal(http.StatusOK))
		var created struct {
			ConversationID string `json:"conversationId"`
		}
		decodeInto(raw, &created)

		status, raw = request(http.MethodPost, s.url+"/api/v1/me/claim-guest",
			map[string]string{"guestId": "device-claim"}, accountHeaders("ref-claim"))

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			Claimed int `json:"claimed"`
		}
		decodeInto(raw, &body)
		Expect(body.Claimed).To(Equal(1))
		Expect(scalarString("select owner_type from conversations where id = $1", created.ConversationID)).
			To(Equal("account"))
		Expect(scalarString("select owner_key from conversations where id = $1", created.ConversationID)).
			To(Equal("ref-claim"))
	})

	It("重复认领返回零", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		headers := guestHeaders("device-claim-again", "10.20.30.44")
		status, _ := request(http.MethodPost, s.url+"/api/v1/conversations",
			map[string]any{"kind": "single", "sageId": 3}, headers)
		Expect(status).To(Equal(http.StatusOK))

		status, raw := request(http.MethodPost, s.url+"/api/v1/me/claim-guest",
			map[string]string{"guestId": "device-claim-again"}, accountHeaders("ref-claim-again"))
		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			Claimed int `json:"claimed"`
		}
		decodeInto(raw, &body)
		Expect(body.Claimed).To(Equal(1))

		status, raw = request(http.MethodPost, s.url+"/api/v1/me/claim-guest",
			map[string]string{"guestId": "device-claim-again"}, accountHeaders("ref-claim-again"))
		Expect(status).To(Equal(http.StatusOK))
		decodeInto(raw, &body)
		Expect(body.Claimed).To(Equal(0))
	})
})

var _ = Describe("POST /api/v1/codes/redeem", func() {
	It("邀请码给账号入账 50000", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-invite")
		_, err := pool.Exec(context.Background(),
			"insert into invite_codes (code, amount_fish) values ('INVITE-A', 50000)")
		Expect(err).NotTo(HaveOccurred())

		status, raw := request(http.MethodPost, s.url+"/api/v1/codes/redeem",
			map[string]string{"code": "INVITE-A"}, accountHeaders("ref-invite"))

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			AmountFish  int64  `json:"amountFish"`
			BalanceFish int64  `json:"balanceFish"`
			Kind        string `json:"kind"`
		}
		decodeInto(raw, &body)
		Expect(body.AmountFish).To(Equal(int64(50000)))
		Expect(body.BalanceFish).To(Equal(int64(60000)))
		Expect(body.Kind).To(Equal("invite"))
		Expect(scalarInt64("select balance_fish from wallets")).To(Equal(int64(60000)))
		Expect(scalarInt("select count(*) from ledger_entries where kind = 'invite'")).To(Equal(1))
		Expect(scalarInt("select count(*) from code_redemptions")).To(Equal(1))
	})

	It("同一个邀请码对同一账号只能用一次", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-invite-twice")
		_, err := pool.Exec(context.Background(),
			"insert into invite_codes (code, amount_fish) values ('INVITE-B', 50000)")
		Expect(err).NotTo(HaveOccurred())
		status, _ := request(http.MethodPost, s.url+"/api/v1/codes/redeem",
			map[string]string{"code": "INVITE-B"}, accountHeaders("ref-invite-twice"))
		Expect(status).To(Equal(http.StatusOK))

		status, raw := request(http.MethodPost, s.url+"/api/v1/codes/redeem",
			map[string]string{"code": "INVITE-B"}, accountHeaders("ref-invite-twice"))

		Expect(status).To(Equal(http.StatusConflict))
		Expect(errorCode(raw)).To(Equal("CODE_USED"))
		Expect(scalarInt("select count(*) from code_redemptions")).To(Equal(1))
		Expect(scalarInt64("select balance_fish from wallets")).To(Equal(int64(60000)))
	})

	It("兑换码全局只能用一次", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-redeem-a")
		login(s, "ref-redeem-b")
		_, err := pool.Exec(context.Background(),
			"insert into redeem_codes (code, amount_fish) values ('REDEEM-A', 10000)")
		Expect(err).NotTo(HaveOccurred())
		status, _ := request(http.MethodPost, s.url+"/api/v1/codes/redeem",
			map[string]string{"code": "REDEEM-A"}, accountHeaders("ref-redeem-a"))
		Expect(status).To(Equal(http.StatusOK))

		status, raw := request(http.MethodPost, s.url+"/api/v1/codes/redeem",
			map[string]string{"code": "REDEEM-A"}, accountHeaders("ref-redeem-b"))

		Expect(status).To(Equal(http.StatusConflict))
		Expect(errorCode(raw)).To(Equal("CODE_USED"))
		Expect(scalarInt("select count(*) from code_redemptions")).To(Equal(1))
	})

	It("小写码面能兑换成功", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-lower")
		_, err := pool.Exec(context.Background(),
			"insert into redeem_codes (code, amount_fish) values ('REDEEM-LOWER', 10000)")
		Expect(err).NotTo(HaveOccurred())

		status, raw := request(http.MethodPost, s.url+"/api/v1/codes/redeem",
			map[string]string{"code": "redeem-lower"}, accountHeaders("ref-lower"))

		Expect(status).To(Equal(http.StatusOK))
		var body struct {
			Kind string `json:"kind"`
		}
		decodeInto(raw, &body)
		Expect(body.Kind).To(Equal("redeem"))
		Expect(scalarString("select code from code_redemptions")).To(Equal("REDEEM-LOWER"))
	})

	It("不存在的码返回 404 且不写流水", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-nocode")
		before := scalarInt("select count(*) from ledger_entries")

		status, raw := request(http.MethodPost, s.url+"/api/v1/codes/redeem",
			map[string]string{"code": "NO-SUCH-CODE"}, accountHeaders("ref-nocode"))

		Expect(status).To(Equal(http.StatusNotFound))
		Expect(errorCode(raw)).To(Equal("CODE_INVALID"))
		Expect(scalarInt("select count(*) from ledger_entries")).To(Equal(before))
		Expect(scalarInt("select count(*) from code_redemptions")).To(Equal(0))
	})
})

var _ = Describe("流式超时", func() {
	It("首字超时按首字前失败处理：该条中断、轮暂停、不计费", func() {
		s := newStack(fake.Config{FirstTokenDelay: time.Second}, conversationapp.StreamConfig{
			FirstTokenTimeout: 50 * time.Millisecond,
		})
		defer s.server.Close()
		login(s, "ref-first-timeout")
		conversation := openSingle(s, "ref-first-timeout", 3)

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("first-timeout"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-first-timeout"))

		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarString("select status from rounds")).To(Equal("paused"))
		Expect(scalarString("select status from messages where role = 'sage'")).To(Equal("cut"))
		Expect(scalarTime("select first_text_at from messages where role = 'sage'")).To(BeNil())
		Expect(scalarInt("select count(*) from ledger_entries where kind = 'charge'")).To(Equal(0))
		names := eventNames(parseEvents(string(raw)))
		Expect(names).To(ContainElement("round_paused"))
		expectOrder(names, "seat_done", "round_paused")
	})

	It("整体超时按连接断开处理：已出首字的应答照计一条、轮暂停", func() {
		s := newStack(fake.Config{}, conversationapp.StreamConfig{
			TotalTimeout: 100 * time.Millisecond,
		})
		defer s.server.Close()
		login(s, "ref-total-timeout")
		conversation := openSingle(s, "ref-total-timeout", 3)

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("total-timeout"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-total-timeout"))

		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarString("select status from rounds")).To(Equal("paused"))
		Expect(scalarString("select status from messages where role = 'sage'")).To(Equal("cut"))
		Expect(scalarTime("select first_text_at from messages where role = 'sage'")).NotTo(BeNil())
		Expect(scalarInt("select count(*) from ledger_entries where kind = 'charge'")).To(Equal(1))
		Expect(scalarInt("select charged_count from rounds")).To(Equal(1))
		Expect(eventNames(parseEvents(string(raw)))).To(ContainElement("round_paused"))
	})
})

var _ = Describe("群聊某一位没出首字", func() {
	It("该位中断、本轮暂停，只计已经出首字的席位", func() {
		s := newStack(fake.Config{EmptySeats: []int{2}})
		defer s.server.Close()
		login(s, "ref-empty-seat")
		conversation := openGroup(s, "ref-empty-seat")

		status, raw := request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("empty-seat"), "input": "怎么做事", "trigger": "question"},
			accountHeaders("ref-empty-seat"))

		Expect(status).To(Equal(http.StatusOK))
		Expect(scalarString("select status from rounds")).To(Equal("paused"))
		Expect(scalarInt("select charged_count from rounds")).To(Equal(1))
		Expect(scalarInt("select count(*) from ledger_entries where kind = 'charge'")).To(Equal(1))
		Expect(scalarString("select status from messages where seat_order = 1")).To(Equal("done"))
		Expect(scalarString("select status from messages where seat_order = 2")).To(Equal("cut"))
		Expect(scalarString("select status from messages where seat_order = 3")).To(Equal("thinking"))

		events := parseEvents(string(raw))
		paused, ok := firstEvent(events, "round_paused")
		Expect(ok).To(BeTrue())
		Expect(paused["messageId"]).To(Equal(scalarString("select id from messages where seat_order = 2")))
	})
})

var _ = Describe("余额与流水对账", func() {
	It("初始额度、兑换与按条计费混合后余额等于流水合计，charged_count 等于该轮流水条数", func() {
		s := newStack(fake.Config{})
		defer s.server.Close()
		login(s, "ref-reconcile")
		_, err := pool.Exec(context.Background(),
			"insert into redeem_codes (code, amount_fish) values ('RECONCILE-A', 50000)")
		Expect(err).NotTo(HaveOccurred())
		status, _ := request(http.MethodPost, s.url+"/api/v1/codes/redeem",
			map[string]string{"code": "RECONCILE-A"}, accountHeaders("ref-reconcile"))
		Expect(status).To(Equal(http.StatusOK))
		conversation := openSingle(s, "ref-reconcile", 3)
		status, _ = request(http.MethodPost,
			s.url+"/api/v1/conversations/"+conversation+"/rounds",
			map[string]any{"requestId": requestID("reconcile"), "input": "怎么开始", "trigger": "question"},
			accountHeaders("ref-reconcile"))
		Expect(status).To(Equal(http.StatusOK))

		balance := scalarInt64("select balance_fish from wallets")
		ledgerSum := scalarInt64("select coalesce(sum(amount_fish), 0) from ledger_entries")
		Expect(balance).To(Equal(ledgerSum))

		roundID := scalarString("select id from rounds")
		charged := scalarInt("select charged_count from rounds where id = $1", roundID)
		entries := scalarInt(
			"select count(*) from ledger_entries where kind = 'charge' and ref_type = 'round' and ref_id = $1",
			roundID,
		)
		Expect(charged).To(Equal(entries))
	})
})
