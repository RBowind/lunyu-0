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
