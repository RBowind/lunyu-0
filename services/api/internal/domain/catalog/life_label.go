package catalog

import "strings"

// DeriveLifeLabel 把生卒展示写法拼成目录下发的生卒串。
// 规则与设计源的 shortLife 一致：各去掉开头的「约」「公元」与结尾的「年」，公元前保留「前」，以「 — 」拼接。
func DeriveLifeLabel(birthLabel, deathLabel string) string {
	birth := lifeLabelPart(birthLabel)
	death := lifeLabelPart(deathLabel)
	switch {
	case birth == "" && death == "":
		return ""
	case birth == "":
		return death
	case death == "":
		return birth
	default:
		return birth + " — " + death
	}
}

func lifeLabelPart(label string) string {
	s := strings.TrimSpace(label)
	if s == "" {
		return ""
	}
	s = strings.TrimSuffix(s, "年")
	s = strings.TrimPrefix(s, "约")
	s = strings.TrimPrefix(s, "公元")
	return s
}
