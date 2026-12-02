package conversation

import "strings"

// MaxInputRunes 是一轮输入允许落库的最大字数。
const MaxInputRunes = 1000

// NormalizeInput 去掉首尾空白并按上限截断，截断处不会出现半个字符。
func NormalizeInput(raw string) string {
	trimmed := strings.TrimSpace(raw)
	runes := []rune(trimmed)
	if len(runes) <= MaxInputRunes {
		return trimmed
	}
	return string(runes[:MaxInputRunes])
}
