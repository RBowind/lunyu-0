// Command seedgen 从设计源提取的 JSON 生成种子迁移，派生字段只用领域规则计算。
// 用法（在 services/api 下）：go run ./cmd/seedgen [-in migrations/data/sages.json] [-up migrations/000002_seed_sages.up.sql] [-down migrations/000002_seed_sages.down.sql]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"lunyu/internal/domain/catalog"
)

type sourceSage struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Birth     string   `json:"birth"`
	Death     string   `json:"death"`
	Thoughts  []string `json:"thoughts"`
	Portrait  string   `json:"portrait"`
	Welcome   string   `json:"welcome"`
	Questions []string `json:"questions"`
}

func main() {
	input := flag.String("in", "migrations/data/sages.json", "设计源提取结果")
	up := flag.String("up", "migrations/000002_seed_sages.up.sql", "种子迁移输出")
	down := flag.String("down", "migrations/000002_seed_sages.down.sql", "种子回滚输出")
	flag.Parse()

	if err := run(*input, *up, *down); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(input, upPath, downPath string) error {
	payload, err := os.ReadFile(input) // #nosec G304 -- 命令行工具读取调用方显式给出的输入路径
	if err != nil {
		return fmt.Errorf("读取 %s: %w", input, err)
	}
	var sages []sourceSage
	if err := json.Unmarshal(payload, &sages); err != nil {
		return fmt.Errorf("解析 %s: %w", input, err)
	}
	if len(sages) == 0 {
		return fmt.Errorf("%s 里没有智者", input)
	}

	var up strings.Builder
	up.WriteString("-- 由 tools/seedgen 生成，数据来源为设计源 data.js 的 SAGES 数组，不要手改。\n")
	up.WriteString("-- 重新生成：node tools/extract-sages.mjs <data.js> && cd services/api && go run ./cmd/seedgen\n")
	up.WriteString("-- status 不在冲突更新列里：重跑种子不覆盖后台已下架的智者。\n")
	up.WriteString("insert into sages (id, name, title, thoughts, portrait_url, welcome, questions, persona_prompt, birth_label, death_label, life_label, status, sort_order)\nvalues\n")
	for i, sage := range sages {
		fmt.Fprintf(&up, "  (%d, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, 'online', %d)",
			sage.ID,
			quote(sage.Name),
			quote(sage.Title),
			array(sage.Thoughts),
			quote(sage.Portrait),
			quote(sage.Welcome),
			array(sage.Questions),
			quote(personaPrompt(sage)),
			quote(sage.Birth),
			quote(sage.Death),
			quote(catalog.DeriveLifeLabel(sage.Birth, sage.Death)),
			i+1,
		)
		if i < len(sages)-1 {
			up.WriteString(",\n")
		} else {
			up.WriteString("\n")
		}
	}
	up.WriteString("on conflict (id) do update set\n")
	up.WriteString("  name = excluded.name,\n")
	up.WriteString("  title = excluded.title,\n")
	up.WriteString("  thoughts = excluded.thoughts,\n")
	up.WriteString("  portrait_url = excluded.portrait_url,\n")
	up.WriteString("  welcome = excluded.welcome,\n")
	up.WriteString("  questions = excluded.questions,\n")
	up.WriteString("  persona_prompt = excluded.persona_prompt,\n")
	up.WriteString("  birth_label = excluded.birth_label,\n")
	up.WriteString("  death_label = excluded.death_label,\n")
	up.WriteString("  life_label = excluded.life_label,\n")
	up.WriteString("  sort_order = excluded.sort_order;\n")

	if err := os.WriteFile(upPath, []byte(up.String()), 0o600); err != nil {
		return fmt.Errorf("写入 %s: %w", upPath, err)
	}

	ids := make([]string, 0, len(sages))
	for _, sage := range sages {
		ids = append(ids, fmt.Sprintf("%d", sage.ID))
	}
	down := "-- 由 tools/seedgen 生成，仅用于人工回滚种子。\n" +
		"delete from sages where id in (" + strings.Join(ids, ", ") + ");\n"
	if err := os.WriteFile(downPath, []byte(down), 0o600); err != nil {
		return fmt.Errorf("写入 %s: %w", downPath, err)
	}
	fmt.Printf("已写入 %s 与 %s，共 %d 位智者\n", upPath, downPath, len(sages))
	return nil
}

func personaPrompt(sage sourceSage) string {
	return fmt.Sprintf("你的身份是%s。思想脉络：%s。", sage.Title, strings.Join(sage.Thoughts, "、"))
}

func quote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func array(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, quote(value))
	}
	return "array[" + strings.Join(quoted, ", ") + "]::text[]"
}
