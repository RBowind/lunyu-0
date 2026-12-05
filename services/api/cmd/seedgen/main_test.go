package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleSages = `[
  {
    "id": 3,
    "name": "孔子",
    "title": "思想家",
    "seaGroup": "human_sages",
    "characterType": "human",
    "birth": "前551",
    "death": "前479",
    "thoughts": ["仁", "礼"],
    "portrait": "assets/portraits/sage-3.webp",
    "welcome": "有朋自远方来。",
    "questions": ["何为仁？", "何为礼？", "何为学？"],
    "personaPrompt": "你是孔子，思想家。",
    "sortOrder": 0
  },
  {
    "id": 4,
    "name": "O'Neil",
    "title": "航海者",
    "seaGroup": "origin",
    "characterType": "original",
    "birth": "1900",
    "death": "",
    "thoughts": ["远航"],
    "portrait": "assets/portraits/sage-4.webp",
    "welcome": "出发。",
    "questions": ["去哪？", "为何？", "何时？"],
    "personaPrompt": "你是航海者。",
    "sortOrder": 10
  }
]`

func writeSource(t *testing.T, payload string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sages.json")
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	return path
}

func TestRunWritesSeedAndDownMigration(t *testing.T) {
	dir := t.TempDir()
	input := writeSource(t, sampleSages)
	upPath := filepath.Join(dir, "seed.up.sql")
	downPath := filepath.Join(dir, "seed.down.sql")

	if err := run(input, upPath, downPath); err != nil {
		t.Fatalf("run: %v", err)
	}

	up, err := os.ReadFile(upPath)
	if err != nil {
		t.Fatalf("read up: %v", err)
	}
	down, err := os.ReadFile(downPath)
	if err != nil {
		t.Fatalf("read down: %v", err)
	}
	upSQL := string(up)
	for _, want := range []string{
		"insert into sages",
		"'O''Neil'",
		"array['仁', '礼']::text[]",
		"'前551 — 前479'",
		"'origin'",
		"'original'",
		"'1900'",
		"on conflict (id) do update set",
		"sea_group = excluded.sea_group",
		"character_type = excluded.character_type",
		"where id not in (3, 4)",
		"cardinality(seats) <> 8",
	} {
		if !strings.Contains(upSQL, want) {
			t.Fatalf("up migration does not contain %q:\n%s", want, upSQL)
		}
	}
	for _, want := range []string{
		"drop column if exists character_type",
		"drop column if exists sea_group",
		"cardinality(seats) between 3 and 7",
	} {
		if !strings.Contains(string(down), want) {
			t.Fatalf("down migration does not contain %q:\n%s", want, down)
		}
	}
}

func TestRunRejectsUnreadableSource(t *testing.T) {
	dir := t.TempDir()
	err := run(filepath.Join(dir, "missing.json"), filepath.Join(dir, "up.sql"), filepath.Join(dir, "down.sql"))
	if err == nil {
		t.Fatal("want an error for a missing source file")
	}
}

func TestRunRejectsInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	err := run(writeSource(t, "{"), filepath.Join(dir, "up.sql"), filepath.Join(dir, "down.sql"))
	if err == nil {
		t.Fatal("want an error for invalid JSON")
	}
}

func TestRunRejectsEmptySageList(t *testing.T) {
	dir := t.TempDir()
	err := run(writeSource(t, "[]"), filepath.Join(dir, "up.sql"), filepath.Join(dir, "down.sql"))
	if err == nil {
		t.Fatal("want an error for an empty sage list")
	}
}

func TestRunRejectsUnknownCharacterType(t *testing.T) {
	dir := t.TempDir()
	err := run(writeSource(t, `[
  {"id": 3, "name": "孔子", "title": "思想家", "seaGroup": "human_sages", "characterType": "historical",
   "thoughts": ["仁"], "questions": ["一", "二", "三"], "personaPrompt": "你是孔子。"}
]`), filepath.Join(dir, "up.sql"), filepath.Join(dir, "down.sql"))
	if err == nil {
		t.Fatal("want an error for an unknown character type")
	}
}

func TestRunReportsUnwritableOutputs(t *testing.T) {
	input := writeSource(t, sampleSages)
	dir := t.TempDir()
	missingDir := filepath.Join(dir, "missing")

	if err := run(input, filepath.Join(missingDir, "up.sql"), filepath.Join(dir, "down.sql")); err == nil {
		t.Fatal("want an error when the up migration cannot be written")
	}
	if err := run(input, filepath.Join(dir, "up.sql"), filepath.Join(missingDir, "down.sql")); err == nil {
		t.Fatal("want an error when the down migration cannot be written")
	}
}

func TestFormattingHelpers(t *testing.T) {
	if got, want := quote("O'Neil"), "'O''Neil'"; got != want {
		t.Fatalf("quote = %q, want %q", got, want)
	}
	if got, want := array([]string{"仁", "O'Neil"}), "array['仁', 'O''Neil']::text[]"; got != want {
		t.Fatalf("array = %q, want %q", got, want)
	}
}
