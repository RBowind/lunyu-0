package conversation

import (
	"errors"
	"sort"
)

const (
	// SeaGroupHuman 是濠梁圣哲所在的海域，只进私聊。
	SeaGroupHuman = "human_sages"
	// CharacterTypeHuman 是真实历史人物。
	CharacterTypeHuman = "human"
	// CharacterTypeOriginal 是原创智者。
	CharacterTypeOriginal = "original"
)

// ErrMatchEmpty 表示按话题选不出足够的在线智者。
var ErrMatchEmpty = errors.New("match empty")

// OriginalSeaGroups 是八片原创海的固定顺序。
var OriginalSeaGroups = []string{
	"origin", "creation", "mind", "nurture", "phenomena", "order", "inspiration", "future",
}

// SageProfile 是生成应答与编制圆桌所需的最小智者档案。
type SageProfile struct {
	ID            int
	Name          string
	Title         string
	Welcome       string
	Persona       string
	Thoughts      []string
	SeaGroup      string
	CharacterType string
	SortOrder     int
}

// SelectCouncil 从候选智者里按话题排序选出固定八席：八片原创海各一位，濠梁圣哲不参加。
// rankedIDs 里先出现的海优先；某海没有出现在 rankedIDs 时，用该海 sort_order 最前的一位补位。
func SelectCouncil(candidates []SageProfile, rankedIDs []int) ([]int, error) {
	byID := make(map[int]SageProfile, len(candidates))
	eligible := make([]SageProfile, 0, len(candidates))
	for _, candidate := range candidates {
		if !isOriginal(candidate) {
			continue
		}
		if _, exists := byID[candidate.ID]; exists {
			continue
		}
		byID[candidate.ID] = candidate
		eligible = append(eligible, candidate)
	}

	selected := make([]int, 0, CouncilSeats)
	usedSeas := make(map[string]bool, CouncilSeats)
	for _, id := range rankedIDs {
		candidate, ok := byID[id]
		if !ok || usedSeas[candidate.SeaGroup] {
			continue
		}
		usedSeas[candidate.SeaGroup] = true
		selected = append(selected, candidate.ID)
	}

	sort.SliceStable(eligible, func(i, j int) bool {
		if eligible[i].SortOrder != eligible[j].SortOrder {
			return eligible[i].SortOrder < eligible[j].SortOrder
		}
		return eligible[i].ID < eligible[j].ID
	})
	for _, candidate := range eligible {
		if len(selected) == CouncilSeats {
			break
		}
		if usedSeas[candidate.SeaGroup] {
			continue
		}
		usedSeas[candidate.SeaGroup] = true
		selected = append(selected, candidate.ID)
	}

	if len(selected) < CouncilSeats {
		return nil, ErrMatchEmpty
	}
	return selected, nil
}

func isOriginal(candidate SageProfile) bool {
	if candidate.CharacterType == CharacterTypeHuman || candidate.SeaGroup == SeaGroupHuman {
		return false
	}
	for _, group := range OriginalSeaGroups {
		if candidate.SeaGroup == group {
			return true
		}
	}
	return false
}
