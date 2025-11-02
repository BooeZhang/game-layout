package router

import (
	"sync/atomic"
)

// RouteReader 路由读接口 - 抽象存储实现
type RouteReader interface {
	Get(msgType uint32) (*RouteInfo, bool)
	Snapshot() []*RouteInfo
	ServiceSnapshot() []string
}

// InMemoryRouteReader 基于内存的路由读实现
type InMemoryRouteReader struct {
	table   atomic.Value
	servers atomic.Value
}

// NewInMemoryRouteReader 创建新的内存路由读实例
func NewInMemoryRouteReader() *InMemoryRouteReader {
	r := &InMemoryRouteReader{}
	r.table.Store(make(map[uint32]*RouteInfo)) // 初始化
	return r
}

// Replace 全量替换路由表
func (r *InMemoryRouteReader) Replace(all []*RouteInfo) {
	m := make(map[uint32]*RouteInfo, len(all))
	s := make(map[string]struct{})
	for _, v := range all {
		if v.Enabled {
			m[v.MsgType] = v
			s[v.ServiceName] = struct{}{}
		}
	}

	r.table.Store(m)
	r.servers.Store(s)
}

// Get 获取单条路由
func (r *InMemoryRouteReader) Get(msgType uint32) (*RouteInfo, bool) {
	m := r.table.Load().(map[uint32]*RouteInfo)
	v, ok := m[msgType]
	return v, ok
}

// Snapshot 提供不可变快照以供遍历
func (r *InMemoryRouteReader) Snapshot() []*RouteInfo {
	if r.table.Load() == nil {
		return []*RouteInfo{}
	}
	routes := r.table.Load().(map[uint32]*RouteInfo)
	out := make([]*RouteInfo, 0, len(routes))
	for _, v := range routes {
		out = append(out, v)
	}
	return out
}

// ServiceSnapshot 获取所有服务名称快照
func (r *InMemoryRouteReader) ServiceSnapshot() []string {
	if r.servers.Load() == nil {
		return []string{}
	}

	servers := r.servers.Load().(map[string]struct{})
	out := make([]string, 0, len(servers))
	for k := range servers {
		out = append(out, k)
	}
	return out
}
