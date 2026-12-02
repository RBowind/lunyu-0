package code_test

import (
	"errors"
	"strings"
	"testing"

	"lunyu/internal/domain/code"
)

func TestNormalize(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "去空白", raw: "  invite-abc  ", want: "INVITE-ABC"},
		{name: "小写转大写", raw: "redeem_2026", want: "REDEEM_2026"},
		{name: "原样大写", raw: "LV-0001", want: "LV-0001"},
		{name: "数字与连字符", raw: "a1-b2", want: "A1-B2"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := code.Normalize(testCase.raw)
			if err != nil {
				t.Fatalf("Normalize(%q) error: %v", testCase.raw, err)
			}
			if got != testCase.want {
				t.Fatalf("Normalize(%q) = %q, want %q", testCase.raw, got, testCase.want)
			}
		})
	}
}

func TestNormalizeRejectsInvalid(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{name: "空串", raw: ""},
		{name: "只有空白", raw: "   "},
		{name: "超过长度上限", raw: strings.Repeat("A", code.MaxLength+1)},
		{name: "含非 ASCII 字符", raw: "邀请码"},
		{name: "含内嵌空格", raw: "AB CD"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := code.Normalize(testCase.raw); !errors.Is(err, code.ErrInvalidCode) {
				t.Fatalf("Normalize(%q) error = %v, want ErrInvalidCode", testCase.raw, err)
			}
		})
	}
}

func TestAmount(t *testing.T) {
	if got := code.Amount(code.KindInvite); got != 50_000 {
		t.Fatalf("邀请码额度 = %d, want 50,000", got)
	}
	if got := code.Amount(code.KindRedeem); got != 10_000 {
		t.Fatalf("兑换码额度 = %d, want 10,000", got)
	}
	if got := code.Amount(code.Kind("other")); got != 0 {
		t.Fatalf("未知码种额度 = %d, want 0", got)
	}
}
