// Package catalog 持有智者档案与生卒展示串的派生规则，只依赖标准库。
package catalog

// Status 是智者档案的上下架状态。
type Status string

const (
	// StatusOnline 表示智者出现在目录与阵容选人中。
	StatusOnline Status = "online"
	// StatusOffline 表示智者已下架，不再出现在目录里。
	StatusOffline Status = "offline"
)

// Sage 是一位智者的完整档案，字段与 sages 表一一对应。
type Sage struct {
	ID            int
	Name          string
	Title         string
	Thoughts      []string
	PortraitURL   string
	Welcome       string
	Questions     []string
	PersonaPrompt string
	BirthLabel    string
	DeathLabel    string
	LifeLabel     string
	Status        Status
	SortOrder     int
	SeaGroup      string
	CharacterType string
}
