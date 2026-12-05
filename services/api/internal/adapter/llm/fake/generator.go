// Package fake 实现模型端口的假应答，用于前端联调与自动化测试。
package fake

import (
	"context"
	"errors"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"time"

	app "lunyu/internal/app/conversation"
)

// ErrCut 表示假实现按配置在正文中途断流。
var ErrCut = errors.New("fake upstream cut")

// Config 是假实现的可调开关。
type Config struct {
	FirstTokenDelay time.Duration
	CutAfterChars   int
	Empty           bool
	// EmptySeats 按座位号返回空流，用来脚本化群聊里某一位没出首字的分支。
	EmptySeats []int
	MatchEmpty bool
}

// Generator 按固定节奏逐片送出正文。
type Generator struct {
	config Config
}

// New 装配假生成器。
func New(config Config) *Generator {
	return &Generator{config: config}
}

// Generate 先等首字延迟，再按小片送出正文；配置命中时中途断流或直接空应答。
// 带续写前缀时按同一输入生成完整正文，跳过前缀后只送剩余部分；
// 断流开关只作用于从头生成，续写视为上游已经恢复。
func (g *Generator) Generate(ctx context.Context, request app.GenerateRequest) (<-chan app.Delta, error) {
	stream := make(chan app.Delta)
	go func() {
		defer close(stream)
		if !wait(ctx, g.config.FirstTokenDelay) {
			return
		}
		if g.config.Empty || hasSeat(g.config.EmptySeats, request.Seat) {
			return
		}

		text := responseText(request)
		sent := 0
		for _, piece := range splitPieces(remainingText(text, request.Written)) {
			if request.Written == "" && g.config.CutAfterChars > 0 && sent >= g.config.CutAfterChars {
				send(ctx, stream, app.Delta{Err: ErrCut})
				return
			}
			if !send(ctx, stream, app.Delta{Text: piece}) {
				return
			}
			sent += len([]rune(piece))
			if !wait(ctx, 12*time.Millisecond) {
				return
			}
		}
		if request.Written == "" && g.config.CutAfterChars > 0 && sent >= g.config.CutAfterChars {
			send(ctx, stream, app.Delta{Err: ErrCut})
		}
	}()
	return stream, nil
}

// MatchSeats 按话题把全量候选排成确定性顺序，同一话题总得到同一顺序；开关命中时一位也不选。
func (g *Generator) MatchSeats(ctx context.Context, request app.MatchRequest) ([]int, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if g.config.MatchEmpty {
		return nil, nil
	}

	ranked := make([]rankedID, 0, len(request.Candidates))
	for _, candidate := range request.Candidates {
		hash := fnv.New64a()
		_, _ = hash.Write([]byte(request.Topic))
		_, _ = hash.Write([]byte{0})
		_, _ = hash.Write([]byte(strconv.Itoa(candidate.ID)))
		ranked = append(ranked, rankedID{id: candidate.ID, score: hash.Sum64()})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score < ranked[j].score
		}
		return ranked[i].id < ranked[j].id
	})
	ids := make([]int, 0, len(ranked))
	for _, item := range ranked {
		ids = append(ids, item.id)
	}
	return ids, nil
}

type rankedID struct {
	id    int
	score uint64
}

// hasSeat 报告座位号是否在脚本里；座位号为 0 表示调用方没有带座位，不命中。
func hasSeat(seats []int, seat int) bool {
	if seat == 0 {
		return false
	}
	for _, item := range seats {
		if item == seat {
			return true
		}
	}
	return false
}

func wait(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func send(ctx context.Context, stream chan<- app.Delta, delta app.Delta) bool {
	select {
	case <-ctx.Done():
		return false
	case stream <- delta:
		return true
	}
}

func splitPieces(text string) []string {
	runes := []rune(text)
	pieces := make([]string, 0, len(runes))
	for index := 0; index < len(runes); {
		size := 1
		if index+2 <= len(runes) && (index/2)%2 == 1 {
			size = 2
		}
		end := index + size
		if end > len(runes) {
			end = len(runes)
		}
		pieces = append(pieces, string(runes[index:end]))
		index = end
	}
	return pieces
}

// remainingText 按「一次生成」的完整正文裁掉已经保存的前缀。
// 前缀不是完整正文的开头时，退回完整正文，保证不会凭空丢字。
func remainingText(full, written string) string {
	runes := []rune(full)
	prefix := []rune(written)
	if len(prefix) == 0 || len(prefix) > len(runes) {
		return full
	}
	if string(runes[:len(prefix)]) != written {
		return full
	}
	return string(runes[len(prefix):])
}

// carried 把前面各席已落定的正文各摘一小段写进来，后一席是否拿到前文就看得出来。
func carried(earlier []app.SeatSpeech) string {
	if len(earlier) == 0 {
		return ""
	}
	parts := make([]string, 0, len(earlier))
	for _, speech := range earlier {
		parts = append(parts, speech.SageName+"「"+excerpt(speech.Text, 12)+"」")
	}
	return "前面说到：" + strings.Join(parts, "；") + "。\n\n"
}

// excerpt 把一段正文裁到最多 limit 个字，超出的部分用省略号收尾。
func excerpt(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

func responseText(request app.GenerateRequest) string {
	input := []rune(request.Input)
	if len(input) > 40 {
		input = input[:40]
	}
	name := request.Sage.Name
	if name == "" {
		name = "我"
	}
	return name + "答：「" + string(input) + "」。\n\n" + carried(request.Earlier) +
		"先说第一层：这件事不能急着要一个结论，先看清楚你怕的是什么，你要的又是什么。\n\n" +
		"再说第二层：把问题拆成能验证的小块，一次只推进一步，走不通就回头。\n\n" +
		"最后一层：想清楚就去做，在事上磨，答案会在做的过程里长出来。"
}
