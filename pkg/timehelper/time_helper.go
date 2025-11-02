package timehelper

import (
	"time"
)

// GetNow 获取当前时间
func GetNow() time.Time {
	return time.Now()
}

// GetNowUnix 获取当前时间的Unix时间戳
func GetNowUnix() int64 {
	return time.Now().Unix()
}
