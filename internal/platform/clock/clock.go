// Package clock 提供业务时间的唯一来源，测试可替换。
package clock

import "time"

// Clock 返回当前时间。
type Clock interface {
	Now() time.Time
}

// System 使用系统时间。
type System struct{}

// Now 返回当前时刻。
func (System) Now() time.Time { return time.Now() }
