package integration_test

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	. "github.com/onsi/gomega"

	conversationapp "lunyu/internal/app/conversation"
)

// intsToStrings 把标识数组转成逗号分隔的串，用来比对库里的阵容。
func intsToStrings(values []int) []string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, strconv.Itoa(value))
	}
	return parts
}

// seedHistory 在库里铺一段历史消息，用来验分页游标。
func seedHistory(conversationID string, count int) {
	roundID := conversationapp.NewID()
	_, err := pool.Exec(context.Background(),
		"insert into rounds (id, conversation_id, seq, request_id, trigger, user_input, status, created_at, updated_at) "+
			"values ($1, $2, 1, 'history', 'question', '历史', 'settled', now(), now())",
		roundID, conversationID)
	Expect(err).NotTo(HaveOccurred())

	for index := 1; index <= count; index++ {
		_, err := pool.Exec(context.Background(),
			"insert into messages (id, conversation_id, round_id, seq, role, content, status, created_at) "+
				"values ($1, $2, $3, $4, 'user', $5, 'done', now())",
			conversationapp.NewID(), conversationID, roundID, index,
			fmt.Sprintf("第 %d 条", index))
		Expect(err).NotTo(HaveOccurred())
	}
}

// arrayToString 把库里的整数数组读成逗号分隔的串。
func arrayToString(raw string) string {
	return strings.ReplaceAll(strings.Trim(raw, "{}"), " ", "")
}
