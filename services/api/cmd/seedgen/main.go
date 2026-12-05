// Command seedgen 从 packages/contracts/sages.json 生成 2.0 种子迁移，派生字段只用领域规则计算。
// 用法（在 services/api 下）：go run ./cmd/seedgen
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
	ID            int      `json:"id"`
	Name          string   `json:"name"`
	Title         string   `json:"title"`
	SeaGroup      string   `json:"seaGroup"`
	CharacterType string   `json:"characterType"`
	Birth         string   `json:"birth"`
	Death         string   `json:"death"`
	Thoughts      []string `json:"thoughts"`
	Portrait      string   `json:"portrait"`
	Welcome       string   `json:"welcome"`
	Questions     []string `json:"questions"`
	PersonaPrompt string   `json:"personaPrompt"`
	SortOrder     int      `json:"sortOrder"`
}

func main() {
	input := flag.String("in", "../../packages/contracts/sages.json", "2.0 领域契约")
	up := flag.String("up", "migrations/000011_sages_sea_groups.up.sql", "种子迁移输出")
	down := flag.String("down", "migrations/000011_sages_sea_groups.down.sql", "种子回滚输出")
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
	if err := validate(sages); err != nil {
		return fmt.Errorf("%s: %w", input, err)
	}

	up := buildUp(sages)
	if err := os.WriteFile(upPath, []byte(up), 0o600); err != nil {
		return fmt.Errorf("写入 %s: %w", upPath, err)
	}

	down := buildDown()
	if err := os.WriteFile(downPath, []byte(down), 0o600); err != nil {
		return fmt.Errorf("写入 %s: %w", downPath, err)
	}
	fmt.Printf("已写入 %s 与 %s，共 %d 位智者\n", upPath, downPath, len(sages))
	return nil
}

func validate(sages []sourceSage) error {
	if len(sages) == 0 {
		return fmt.Errorf("里没有智者")
	}
	seen := make(map[int]bool, len(sages))
	for _, sage := range sages {
		if sage.ID <= 0 {
			return fmt.Errorf("智者编号必须为正数：%d", sage.ID)
		}
		if seen[sage.ID] {
			return fmt.Errorf("智者编号重复：%d", sage.ID)
		}
		seen[sage.ID] = true
		if strings.TrimSpace(sage.Name) == "" || strings.TrimSpace(sage.Title) == "" {
			return fmt.Errorf("智者 %d 缺姓名或身份", sage.ID)
		}
		if strings.TrimSpace(sage.SeaGroup) == "" {
			return fmt.Errorf("智者 %d 缺海域", sage.ID)
		}
		if sage.CharacterType != "human" && sage.CharacterType != "original" {
			return fmt.Errorf("智者 %d 的 characterType 只能是 human 或 original", sage.ID)
		}
		if len(sage.Questions) != 3 {
			return fmt.Errorf("智者 %d 需要三条引导问题", sage.ID)
		}
		if len(sage.Thoughts) == 0 || strings.TrimSpace(sage.PersonaPrompt) == "" {
			return fmt.Errorf("智者 %d 缺思想或人格配置", sage.ID)
		}
	}
	return nil
}

func buildUp(sages []sourceSage) string {
	var up strings.Builder
	up.WriteString("-- 由 cmd/seedgen 从 packages/contracts/sages.json 生成，不要手改。\n")
	up.WriteString("-- 重新生成：cd services/api && go run ./cmd/seedgen\n")
	up.WriteString("-- status 不在冲突更新列里：重跑种子不覆盖后台已下架的智者。\n")
	up.WriteString("alter table sages add column if not exists sea_group text not null default '';\n")
	up.WriteString("alter table sages add column if not exists character_type text not null default 'original';\n")
	up.WriteString("alter table sages drop constraint if exists ck_sages_character_type;\n")
	up.WriteString("alter table sages add constraint ck_sages_character_type check (character_type in ('human', 'original'));\n\n")
	up.WriteString("insert into sages (id, name, title, thoughts, portrait_url, welcome, questions, persona_prompt, birth_label, death_label, life_label, status, sort_order, sea_group, character_type)\nvalues\n")
	for index, sage := range sages {
		fmt.Fprintf(&up, "  (%d, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, 'online', %d, %s, %s)",
			sage.ID,
			quote(sage.Name),
			quote(sage.Title),
			array(sage.Thoughts),
			quote(sage.Portrait),
			quote(sage.Welcome),
			array(sage.Questions),
			quote(sage.PersonaPrompt),
			quote(sage.Birth),
			quote(sage.Death),
			quote(catalog.DeriveLifeLabel(sage.Birth, sage.Death)),
			sage.SortOrder,
			quote(sage.SeaGroup),
			quote(sage.CharacterType),
		)
		if index < len(sages)-1 {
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
	up.WriteString("  sort_order = excluded.sort_order,\n")
	up.WriteString("  sea_group = excluded.sea_group,\n")
	up.WriteString("  character_type = excluded.character_type;\n\n")
	up.WriteString("update sages set status = 'offline'\n")
	up.WriteString("where id not in (" + ids(sages) + ");\n\n")
	up.WriteString("-- 旧群聊阵容补齐到八海各一位；已有八席的会话不动。\n")
	up.WriteString("update conversations\n")
	up.WriteString("set seats = (\n")
	up.WriteString("  select array_agg(id order by sort_order, id)\n")
	up.WriteString("  from (\n")
	up.WriteString("    select distinct on (sea_group) id, sort_order\n")
	up.WriteString("    from sages\n")
	up.WriteString("    where character_type = 'original'\n")
	up.WriteString("      and sea_group in ('origin', 'creation', 'mind', 'nurture', 'phenomena', 'order', 'inspiration', 'future')\n")
	up.WriteString("    order by sea_group, sort_order, id\n")
	up.WriteString("  ) picked\n")
	up.WriteString(")\n")
	up.WriteString("where kind = 'group' and cardinality(seats) <> 8;\n\n")
	up.WriteString("alter table conversations drop constraint if exists ck_conversations_seats;\n")
	up.WriteString("alter table conversations add constraint ck_conversations_seats check (seats is null or cardinality(seats) = 8);\n")
	return up.String()
}

func buildDown() string {
	var down strings.Builder
	down.WriteString("-- 由 cmd/seedgen 生成，仅用于人工回滚 2.0 海域编制。\n")
	down.WriteString("-- 种子数据保留，避免删到历史会话与消息引用。\n")
	down.WriteString("alter table conversations drop constraint if exists ck_conversations_seats;\n")
	down.WriteString("update conversations set seats = seats[1:3] where kind = 'group' and cardinality(seats) = 8;\n")
	down.WriteString("alter table conversations add constraint ck_conversations_seats check (seats is null or cardinality(seats) between 3 and 7);\n")
	down.WriteString("alter table sages drop constraint if exists ck_sages_character_type;\n")
	down.WriteString("alter table sages drop column if exists character_type;\n")
	down.WriteString("alter table sages drop column if exists sea_group;\n")
	return down.String()
}

func ids(sages []sourceSage) string {
	values := make([]string, 0, len(sages))
	for _, sage := range sages {
		values = append(values, fmt.Sprintf("%d", sage.ID))
	}
	return strings.Join(values, ", ")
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
