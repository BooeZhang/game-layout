package service

import "sync/atomic"

// 轻量级指标占位。后续可接入 Prometheus。
var (
	routesRegistered uint64
	routesFailed     uint64
)

// 指标自增函数
func incRoutesRegistered() { atomic.AddUint64(&routesRegistered, 1) }
func incRoutesFailed()     { atomic.AddUint64(&routesFailed, 1) }

// ExportMetrics 返回当前指标快照。
func ExportMetrics() map[string]uint64 {
	return map[string]uint64{
		"routes_registered": atomic.LoadUint64(&routesRegistered),
		"routes_failed":     atomic.LoadUint64(&routesFailed),
	}
}
