package service

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gogo/protobuf/proto"
	etcd_client "github.com/rpcxio/rpcx-etcd/client"
	"github.com/smallnest/rpcx/client"

	"game-layout/pkg/config"
	"game-layout/pkg/kvstore"
	"game-layout/pkg/log"
	"game-layout/pkg/router"

	"github.com/rcrowley/go-metrics"
	"github.com/rpcxio/libkv/store"
	"github.com/rpcxio/rpcx-etcd/serverplugin"
	"github.com/smallnest/rpcx/server"
)

// BaseService 基础服务结构体
type BaseService struct {
	ID       string            // 服务唯一 ID
	Name     string            // 服务名称
	Address  string            // 服务监听地址 (host:port)
	Version  string            // 服务版本
	Metadata map[string]string // 服务元数据

	routeMgr    *router.RouteStore // 路由管理器
	routerCount atomic.Int32       // 当前路由数量

	kvStore   kvstore.KV     // 底层 kvStore 实例
	RPCServer *server.Server // RPCX 服务实例
	clients   sync.Map       // serviceName -> XClient

	cfg *config.Config // 配置

	ctx    context.Context
	cancel context.CancelFunc

	notifier *Notifier // 消息通知器
}

// NewBaseService 创建服务实例（未初始化 kvStore 与 registry）。
func NewBaseService(cfg *config.Config, srvCfg *config.ServiceConfig) *BaseService {
	ctx, cancel := context.WithCancel(context.Background())
	srv := &BaseService{
		ID:       srvCfg.ID,
		Name:     srvCfg.Name,
		Address:  srvCfg.Address,
		Version:  srvCfg.Version,
		Metadata: make(map[string]string),
		cfg:      cfg,
		ctx:      ctx,
		cancel:   cancel,
	}
	// 初始化大厅服务（连接etcd等）
	op := &kvstore.Options{
		ConnectionTimeout: cfg.RPC.Timeout,
		Username:          cfg.RPC.UserName,
		Password:          cfg.RPC.Password,
	}
	if err := srv.InitKVStore(cfg.RPC.EtcdEndpoints, op); err != nil {
		log.Fatal().Err(err).Msg("初始化大厅服务失败")
		return nil
	}
	srv.RegisterWithRPCX()

	srv.notifier = NewNotifier(srv, "gateway") // 默认通知器类型为 gateway
	return srv
}

// InitKVStore 初始化底层 kvStore 并创建 registry。
func (bs *BaseService) InitKVStore(endpoints []string, options *kvstore.Options) error {
	kv, err := kvstore.New(kvstore.ETCD, endpoints, options)
	if err != nil {
		return fmt.Errorf("failed to create kvstore: %w", err)
	}
	bs.kvStore = kv
	bs.routeMgr = router.NewRouteStore(kv, "")
	return nil
}

// RegisterRoute 注册单条路由
func (bs *BaseService) RegisterRoute(msgType uint32, method any, metadata ...map[string]string) {
	methodName, err := ExtractMethodNameAndValidate(method)
	if err != nil {
		incRoutesFailed()
		log.Error().Err(err).Uint32("msgType", msgType).Str("service", bs.Name).Msg("extract method name failed")
		return
	}
	var meta map[string]string
	if len(metadata) > 0 && metadata[0] != nil {
		meta = metadata[0]
	}

	r := &router.RouteInfo{
		MsgType:     msgType,
		ServiceName: bs.Name,
		Method:      methodName,
		Version:     bs.Version,
		Enabled:     true,
		Weight:      0,
		Metadata:    meta,
	}

	if err := bs.routeMgr.Register(r); err != nil {
		incRoutesFailed()
		log.Error().Err(err).Uint32("msgType", msgType).Str("service", bs.Name).Msg("register route failed")
		return
	}
	incRoutesRegistered()
	bs.routerCount.Add(1)
	log.Info().Uint32("msgType", msgType).Str("method", methodName).Str("service", bs.Name).Msg("route registered")

	return
}

// RegisterRoutes 批量注册。
func (bs *BaseService) RegisterRoutes(routes []*router.RouteInfo) {
	for _, r := range routes {
		if r == nil {
			continue
		}
		bs.RegisterRoute(r.MsgType, r.Method, r.Metadata)
	}
}

// RegisterWithRPCX 初始化 RPCX server 与 etcd 注册插件
func (bs *BaseService) RegisterWithRPCX() *server.Server {
	s := server.NewServer()
	bs.RPCServer = s
	cfg := config.Get()
	if cfg == nil {
		log.Fatal().Msg("Failed to load config file")
		return nil
	}
	plugin := &serverplugin.EtcdV3RegisterPlugin{
		ServiceAddress: "tcp@" + bs.Address,
		EtcdServers:    cfg.RPC.EtcdEndpoints,
		BasePath:       cfg.RPC.BasePath,
		Metrics:        metrics.NewRegistry(),
		UpdateInterval: time.Minute,
		Options:        &store.Config{ConnectionTimeout: cfg.RPC.Timeout, PersistConnection: true, Username: cfg.RPC.UserName, Password: cfg.RPC.Password},
	}
	if err := plugin.Start(); err != nil {
		log.Fatal().Err(err).Msg("Failed to register plugin")
	}
	s.Plugins.Add(plugin)
	return s
}

// Start 启动服务: 注册服务到RPC -> 启动 RPC 监听
func (bs *BaseService) Start() error {
	go func() {
		if err := bs.RPCServer.Serve("tcp", bs.Address); err != nil {
			log.Fatal().Err(err).Msg("RPC server stopped with error")
		}
	}()
	log.Info().Msgf("Service %s started at %s with %d routes", bs.Name, bs.Address, bs.routerCount.Load())
	return nil
}

// Stop 优雅关闭: 注销路由 -> 关闭 RPC -> 关闭 registry/kvStore
func (bs *BaseService) Stop() error {
	bs.cancel()

	if bs.RPCServer != nil {
		_ = bs.RPCServer.Close()
	}

	// 关闭远程客户端
	bs.CloseClients()

	log.Info().Msgf("Service %s stopped", bs.Name)
	return nil
}

// GetOrCreateXClient 获取或创建指定服务的 XClient
func (bs *BaseService) GetOrCreateXClient(serviceName string) (client.XClient, error) {
	if xclient, exist := bs.clients.Load(serviceName); exist {
		if xc, ok := xclient.(client.XClient); ok {
			return xc, nil
		}
	}
	cfg := config.Get()
	if cfg == nil {
		return nil, fmt.Errorf("config not loaded")
	}

	// 使用 etcd 发现该服务的实例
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
		return nil, fmt.Errorf("failed to create discovery: %w", err)
	}

	option := client.DefaultOption
	option.ConnectTimeout = cfg.RPC.Timeout
	option.IdleTimeout = cfg.RPC.Timeout

	// 失败策略与选择策略可以调整 (Failtry + RandomSelect)
	xclient := client.NewXClient(serviceName, client.Failtry, client.RandomSelect, d, option)
	bs.clients.Store(serviceName, xclient)

	return xclient, nil
}

// CloseClients 关闭所有缓存的 XClient (在 Stop 中调用)
func (bs *BaseService) CloseClients() {
	bs.clients.Range(func(key, value any) bool {
		bs.clients.Delete(key)
		return true
	})
}

// RegisterService 注册 RPC 服务实现
func (bs *BaseService) RegisterService(srv any, metadata ...map[string]string) {
	meta := make(map[string]string)
	if len(metadata) > 0 && metadata[0] != nil {
		meta = metadata[0]
	}

	bs.Metadata = meta
	// 注册服务
	if err := bs.RPCServer.RegisterName(bs.Name, srv, ""); err != nil {
		log.Fatal().Err(err).Msg("注册RPC服务失败")
	}
}

// NotifyPlayer 单玩家通知
func (bs *BaseService) NotifyPlayer(ctx context.Context, playerID string, msgType uint32, payload proto.Message) error {
	if bs.notifier == nil {
		return fmt.Errorf("notifier not initialized")
	}
	return bs.notifier.NotifyPlayer(ctx, playerID, msgType, payload)
}

// NotifyPlayers 多玩家通知
func (bs *BaseService) NotifyPlayers(ctx context.Context, playerIDs []string, msgType uint32, payload proto.Message) error {
	if bs.notifier == nil {
		return fmt.Errorf("notifier not initialized")
	}
	return bs.notifier.NotifyPlayers(ctx, playerIDs, msgType, payload)
}

// Broadcast 广播通知
func (bs *BaseService) Broadcast(ctx context.Context, msgType uint32, payload proto.Message) error {
	if bs.notifier == nil {
		return fmt.Errorf("notifier not initialized")
	}
	return bs.notifier.Broadcast(ctx, msgType, payload)
}
