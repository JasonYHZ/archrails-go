package system

import "time"

// Clock 使用系统 UTC 时钟实现 ports.Clock。
type Clock struct{}

// NewClock 构造系统时钟适配器。
func NewClock() Clock {
	return Clock{}
}

// Now 返回当前 UTC 时间。
func (Clock) Now() time.Time {
	return time.Now().UTC()
}
