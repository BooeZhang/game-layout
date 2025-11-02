package router

// RouteWriter 路由写接口 - 抽象存储实现
type RouteWriter interface {
	Register(r *RouteInfo) error
	Deregister(msgType uint32) error
	BulkRegister(rs []*RouteInfo) error
}
