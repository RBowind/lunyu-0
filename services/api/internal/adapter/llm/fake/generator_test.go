package fake_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"lunyu/internal/adapter/llm/fake"
	app "lunyu/internal/app/conversation"
)

func request() app.GenerateRequest {
	return app.GenerateRequest{
		Sage:  app.SageProfile{ID: 3, Name: "孔子", Persona: "你是孔子。"},
		Input: "一个人怎样才算把一件事想清楚？",
	}
}

func TestFirstTokenWaitsForConfiguredDelay(t *testing.T) {
	generator := fake.New(fake.Config{FirstTokenDelay: 40 * time.Millisecond})

	started := time.Now()
	stream, err := generator.Generate(context.Background(), request())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	first, ok := <-stream
	elapsed := time.Since(started)
	if !ok {
		t.Fatal("stream closed before first token")
	}
	if first.Text == "" {
		t.Fatal("first delta carries no text")
	}
	if elapsed < 30*time.Millisecond {
		t.Fatalf("first token arrived after %s, want about 40ms", elapsed)
	}
}

func TestCutAfterCharsEndsWithCutError(t *testing.T) {
	generator := fake.New(fake.Config{CutAfterChars: 8})

	stream, err := generator.Generate(context.Background(), request())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	var text strings.Builder
	var cut bool
	for delta := range stream {
		if delta.Err != nil {
			cut = errors.Is(delta.Err, fake.ErrCut)
			continue
		}
		text.WriteString(delta.Text)
	}
	if !cut {
		t.Fatal("expected an ErrCut delta")
	}
	if runes := len([]rune(text.String())); runes < 8 {
		t.Fatalf("streamed %d runes before cut, want at least 8", runes)
	}
	if strings.Contains(text.String(), "最后一层") {
		t.Fatal("stream continued past the cut point")
	}
}

func TestEmptyResponseClosesWithoutText(t *testing.T) {
	generator := fake.New(fake.Config{Empty: true})

	stream, err := generator.Generate(context.Background(), request())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for delta := range stream {
		if delta.Text != "" || delta.Err != nil {
			t.Fatalf("empty response produced a delta: %+v", delta)
		}
	}
}

func TestFullResponseIsChunkedAndLongEnough(t *testing.T) {
	generator := fake.New(fake.Config{})

	stream, err := generator.Generate(context.Background(), request())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	pieces := 0
	var text strings.Builder
	for delta := range stream {
		if delta.Err != nil {
			t.Fatalf("unexpected error: %v", delta.Err)
		}
		pieces++
		text.WriteString(delta.Text)
	}
	if pieces < 10 {
		t.Fatalf("got %d pieces, want a chunked stream", pieces)
	}
	if len([]rune(text.String())) < 100 {
		t.Fatalf("response is only %d runes, too short for a stream", len([]rune(text.String())))
	}
}

func candidates() []app.SageProfile {
	profiles := make([]app.SageProfile, 0, 10)
	for index := 1; index <= 10; index++ {
		profiles = append(profiles, app.SageProfile{ID: index, Name: "智者" + string(rune('0'+index))})
	}
	return profiles
}

func TestMatchSeatsIsDeterministicPerTopic(t *testing.T) {
	generator := fake.New(fake.Config{})
	request := app.MatchRequest{Topic: "一个人怎样才算把一件事想清楚？", Candidates: candidates()}

	first, err := generator.MatchSeats(context.Background(), request)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	second, err := generator.MatchSeats(context.Background(), request)
	if err != nil {
		t.Fatalf("match again: %v", err)
	}

	if len(first) != len(second) {
		t.Fatalf("same topic gave %d and %d seats", len(first), len(second))
	}
	for index := range first {
		if first[index] != second[index] {
			t.Fatalf("same topic gave different seats: %v vs %v", first, second)
		}
	}
	if len(first) != len(request.Candidates) {
		t.Fatalf("ranked %d candidates, want all %d", len(first), len(request.Candidates))
	}
	seen := map[int]bool{}
	for _, id := range first {
		if seen[id] {
			t.Fatalf("seat %d chosen twice", id)
		}
		seen[id] = true
	}
}

func TestMatchSeatsVariesWithTopic(t *testing.T) {
	generator := fake.New(fake.Config{})
	left, err := generator.MatchSeats(context.Background(), app.MatchRequest{Topic: "先看清问题", Candidates: candidates()})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	right, err := generator.MatchSeats(context.Background(), app.MatchRequest{Topic: "判断力是练出来的吗", Candidates: candidates()})
	if err != nil {
		t.Fatalf("match: %v", err)
	}

	if len(left) == len(right) && len(left) > 0 {
		same := true
		for index := range left {
			if left[index] != right[index] {
				same = false
				break
			}
		}
		if same {
			t.Fatalf("different topics chose the same seats: %v", left)
		}
	}
}

func TestMatchSeatsEmptySwitch(t *testing.T) {
	generator := fake.New(fake.Config{MatchEmpty: true})

	ids, err := generator.MatchSeats(context.Background(), app.MatchRequest{Topic: "随便", Candidates: candidates()})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("chose %v seats with the empty switch, want none", ids)
	}
}

func TestMatchSeatsReturnsAllCandidates(t *testing.T) {
	generator := fake.New(fake.Config{})

	ids, err := generator.MatchSeats(context.Background(), app.MatchRequest{Topic: "随便", Candidates: candidates()[:2]})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if len(ids) != 2 {
		t.Fatalf("ranked %d candidates from two", len(ids))
	}
}

func TestContinuationAfterCutMatchesOneShotGeneration(t *testing.T) {
	base := request()

	fullStream, err := fake.New(fake.Config{}).Generate(context.Background(), base)
	if err != nil {
		t.Fatalf("generate full: %v", err)
	}
	var full strings.Builder
	for delta := range fullStream {
		if delta.Err != nil {
			t.Fatalf("full generation cut: %v", delta.Err)
		}
		full.WriteString(delta.Text)
	}

	cutStream, err := fake.New(fake.Config{CutAfterChars: 20}).Generate(context.Background(), base)
	if err != nil {
		t.Fatalf("generate cut: %v", err)
	}
	var first strings.Builder
	cutSeen := false
	for delta := range cutStream {
		if delta.Err != nil {
			cutSeen = errors.Is(delta.Err, fake.ErrCut)
			continue
		}
		first.WriteString(delta.Text)
	}
	if !cutSeen {
		t.Fatal("expected the first generation to be cut")
	}
	if !strings.HasPrefix(full.String(), first.String()) {
		t.Fatalf("cut text is not a prefix of the full text: %q", first.String())
	}

	continued := base
	continued.Written = first.String()
	restStream, err := fake.New(fake.Config{CutAfterChars: 20}).Generate(context.Background(), continued)
	if err != nil {
		t.Fatalf("generate continuation: %v", err)
	}
	var rest strings.Builder
	for delta := range restStream {
		if delta.Err != nil {
			t.Fatalf("continuation cut again: %v", delta.Err)
		}
		rest.WriteString(delta.Text)
	}
	if rest.Len() == 0 {
		t.Fatal("continuation produced no text")
	}
	if got := first.String() + rest.String(); got != full.String() {
		t.Fatalf("cut plus continuation = %q, want %q", got, full.String())
	}
}
