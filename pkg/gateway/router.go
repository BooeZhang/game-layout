package gateway

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/rpcxio/libkv/store"
	etcd_client "github.com/rpcxio/rpcx-etcd/client"
	"github.com/smallnest/rpcx/client"

	"game-layout/pkg/config"
	"game-layout/pkg/kvstore"
	"game-layout/pkg/log"
	"game-layout/pkg/types"
	"game-layout/pkg/router"
)

// Router 路由器
type Router struct {
	r       *router.RouteStore // 路由存储
	clients sync.Map           // 客户端缓存 serverName -> client
	ctx     context.Context    // 停止信号
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// NewRouter 创建路由
func NewRouter() *Router {
	ctx, cancel := context.WithCancel(context.Background())

	r := &Router{
		ctx:    ctx,
		cancel: cancel,
	}

	// 初始化路由管理器
	r.r = router.NewRouteStore(kvstore.MustGlobal(), "")
	return r
}

// Start 启动路由器
func (r *Router) Start() error {
	log.Info().Msg("starting router...")
	// 初始加载路由
	if err := r.r.Load(); err != nil {
		return err
	}
	// 启动路由变更监听
	go r.r.StartWatch(r.ctx)
	log.Info().Msg("router started")

	return nil
}

// Stop 停止路由器
func (r *Router) Stop() error {
	log.Info().Msg("stopping router...")

	// 关闭所有 RPC 客户端
	r.clients.Range(func(key, value any) bool {
		if xc, ok := value.(client.XClient); ok && xc != nil {
			_ = xc.Close()
		}
		return true
	})

	// 取消上下文
	if r.cancel != nil {
		r.cancel()
	}
	// 等待所有goroutine结束
	r.wg.Wait()

	log.Info().Msg("simple router stopped")
	return nil
}

// 获取或创建 RPC 客户端
func (r *Router) getOrCreateClient(serviceName string) (client.XClient, error) {
	if v, exists := r.clients.Load(serviceName); exists {
		if xc, ok := v.(client.XClient); ok && xc != nil {
			return xc, nil
		}
	}

	cfg := config.Get()
	d, err := etcd_client.NewEtcdV3Discovery(
		cfg.RPC.BasePath,
		serviceName,
		cfg.RPC.EtcdEndpoints,
		false,
		&store.Config{
			ConnectionTimeout: cfg.RPC.Timeout,
			PersistConnection: true,
			Username:          cfg.RPC.UserName,
			Password:          cfg.RPC.Password,
		},
	)
	if err != nil {
		log.Error().Err(err).Str("serviceName", serviceName).Msg("failed to create etcd discovery")
	}
	xclient := client.NewXClient(serviceName, client.Failtry, client.SelectByUser, d, client.DefaultOption)
	xclient.SetSelector(NewServiceSelector())
	r.clients.Store(serviceName, xclient)
	return xclient, nil
}

// CallByMessageType 根据消息类型调用服务
func (r *Router) CallByMessageType(messageType uint32, req *types.Req) (*types.Resp, error) {
	route, exists := r.r.Reader().Get(messageType)
	if !exists {
		return &types.Resp{
			Raw:  fmt.Appendf(nil, `{"error": "no route found for message type %d"}`, messageType),
			Type: messageType,
			Code: 0,
		}, fmt.Errorf("no route found for message type %d", messageType)
	}

	cx, err := r.getOrCreateClient(route.ServiceName)
	if err != nil {
		return &types.Resp{
			Raw:  fmt.Appendf(nil, `{"error": "rpc client craete error %s"}`, err),
			Type: messageType,
			Code: 0,
		}, fmt.Errorf("rpc client craete error %s", err)
	}

	// 调用服务方法
	resp := &types.Resp{}
	ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()

	err = cx.Call(ctx, route.Method, req, resp)
	if err != nil {
		return &types.Resp{
			Raw:  fmt.Appendf(nil, `{"error": "rpc call failed: %v"}`, err),
			Type: messageType,
			Code: 0,
		}, err
	}

	return resp, nil
}
