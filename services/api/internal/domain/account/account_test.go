package account_test

import (
	"errors"
	"strings"
	"testing"

	"lunyu/internal/domain/account"
)

func TestValidateProfile(t *testing.T) {
	cases := []struct {
		name string
		nick string
		mark string
		want error
	}{
		{name: "合法资料", nick: "阿鱼", mark: "鱼"},
		{name: "首尾空白先去掉", nick: "  阿鱼  ", mark: "灯"},
		{name: "恰好十二字", nick: strings.Repeat("字", 12), mark: "墨"},
		{name: "空白昵称", nick: "   ", mark: "鱼", want: account.ErrNickEmpty},
		{name: "空昵称", nick: "", mark: "鱼", want: account.ErrNickEmpty},
		{name: "超过十二字", nick: strings.Repeat("字", 13), mark: "鱼", want: account.ErrNickTooLong},
		{name: "标记不在六值内", nick: "阿鱼", mark: "星", want: account.ErrAvatarMarkInvalid},
		{name: "标记为空", nick: "阿鱼", mark: "", want: account.ErrAvatarMarkInvalid},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := account.ValidateProfile(testCase.nick, testCase.mark)
			if !errors.Is(err, testCase.want) {
				t.Fatalf("ValidateProfile(%q, %q) = %v, want %v", testCase.nick, testCase.mark, err, testCase.want)
			}
		})
	}
}
