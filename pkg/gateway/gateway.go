package gateway

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/rcrowley/go-metrics"
	"github.com/rpcxio/libkv/store"
	"github.com/rpcxio/rpcx-etcd/serverplugin"
	"github.com/smallnest/rpcx/server"

	"game-layout/pkg/config"
	"game-layout/pkg/gateway/codec"
	"game-layout/pkg/gateway/middleware"
	"game-layout/pkg/gateway/session"
	"game-layout/pkg/gateway/transmission"
	"game-layout/pkg/gateway/transmission/kcp"
	"game-layout/pkg/gateway/transmission/tcp"
	"game-layout/pkg/gateway/transmission/websocket"
	"game-layout/pkg/log"
	"game-layout/pkg/types"
)

var (
	instance   *Gateway
	once       sync.Once
	instanceMu sync.RWMutex
)

// Gateway 网关
type Gateway struct {
	ctx         context.Context
	cfg         *config.Config
	sessionMgr  *session.SessionManager // 会话管理器
	protocolMgr *transmission.Manager   // 协议管理器
	codec       transmission.Codec      // 编解码器
	middlewares []middleware.Middleware // 中间件列表
	mu          sync.RWMutex
	running     bool

	rpcServer *server.Server // RPC服务器
	router    *Router        // 消息路由器
}

// NewGateway 创建网关
func NewGateway(ctx context.Context, cfg *config.Config) *Gateway {
	if cfg == nil {
		panic("cfg cannot be nil")
	}

	var gw *Gateway

	once.Do(func() {
		gw = &Gateway{
			ctx:        ctx,
			cfg:        cfg,
			codec:      codec.NewPacketCodec(),
			sessionMgr: session.NewSessionManager(cfg.Gate.GatewayID),
		}

		// 初始化协议管理器
		gw.protocolMgr = transmission.NewManager(gw)

		// 初始化路由器
		gw.router = NewRouter()

		setGateway(gw)
	})

	return gw
}

// EnableTCP 启用TCP协议
func (gw *Gateway) EnableTCP(config *config.TCPConfig) error {
	tcpProtocol := tcp.NewProtocol(config, gw, gw.codec)
	return gw.protocolMgr.Register(tcpProtocol)
}

// EnableWebSocket 启用WebSocket协议
func (gw *Gateway) EnableWebSocket(config *config.WSConfig) error {
	wsProtocol := websocket.NewProtocol(config, gw, gw.codec)
	return gw.protocolMgr.Register(wsProtocol)
}

// EnableKCP 启用KCP协议
func (gw *Gateway) EnableKCP(config *config.KCPConfig) error {
	kcpProtocol := kcp.NewProtocol(config, gw, gw.codec)
	return gw.protocolMgr.Register(kcpProtocol)
}

// Use 添加中间件
func (gw *Gateway) Use(middleware middleware.Middleware) {
	gw.mu.Lock()
	gw.middlewares = append(gw.middlewares, middleware)
	gw.mu.Unlock()
}

// Start 启动网关
func (gw *Gateway) Start() error {
	gw.mu.Lock()
	if gw.running {
		gw.mu.Unlock()
		return fmt.Errorf("gateway already running")
	}
	gw.running = true
	gw.mu.Unlock()

	log.Info().Str("gateway_id", gw.cfg.Gate.GatewayID).Msg("Starting gateway")

	// 启动 RPC 服务器
	if err := gw.startRPCServer(); err != nil {
		log.Fatal().Err(err).Msg("Failed to start rpc server")
	}

	// 启动路由器
	if err := gw.router.Start(); err != nil {
		log.Fatal().Err(err).Msg("Failed to start router")
	}

	// 启动所有协议
	if err := gw.protocolMgr.StartAll(gw.ctx); err != nil {
		gw.running = false
		return fmt.Errorf("failed to start protocols: %w", err)
	}

	setGateway(gw)

	log.Info().
		Str("gateway_id", gw.cfg.Gate.GatewayID).
		Strs("protocols", gw.protocolMgr.List()).
		Msg("gateway started successfully")

	return nil
}

// Stop 停止网关
func (gw *Gateway) Stop() error {
	gw.mu.Lock()
	if !gw.running {
		gw.mu.Unlock()
		return nil
	}
	gw.running = false
	gw.mu.Unlock()

	log.Info().Msg("Stopping multi-protocol gateway")

	// 停止会话管理器
	if err := gw.sessionMgr.Close(); err != nil {
		log.Error().Err(err).Msg("Error stopping session manager")
	}

	// 停止路由器
	if err := gw.router.Stop(); err != nil {
		log.Error().Err(err).Msg("Error stopping router")
	}

	// 停止所有协议
	if err := gw.protocolMgr.StopAll(gw.ctx); err != nil {
		log.Error().Err(err).Msg("Error stopping protocols")
	}

	log.Info().Msg("Multi-protocol gateway stopped")
	return nil
}

// Broadcast 广播消息
func (gw *Gateway) Broadcast(msgID uint32, data []byte) error {
	packet := codec.NewPacket(msgID, data)

	encoded, err := gw.codec.Encode(packet)
	if err != nil {
		return fmt.Errorf("encode error: %w", err)
	}

	gw.sessionMgr.ForEach(func(session *session.Session) bool {
		if err := session.Write(encoded); err != nil {
			log.Error().Err(err).Str("connID", session.ConnID).Str("UID", session.UID).Msg("Failed to write message")
		}
		return true
	})

	log.Debug().Uint32("msg_id", msgID).Int("size", len(encoded)).Msg("Broadcasting message")
	return nil
}

// BroadcastToIDs 广播消息到指定用户列表
func (gw *Gateway) BroadcastToIDs(uids []string, msgID uint32, data []byte) error {
	packet := codec.NewPacket(msgID, data)
	encoded, err := gw.codec.Encode(packet)
	if err != nil {
		return fmt.Errorf("encode error: %w", err)
	}

	count := 0
	for _, uid := range uids {
		session := gw.sessionMgr.GetSessionByUID(uid)
		if session == nil {
			continue
		}

		if err := session.Write(encoded); err != nil {
			log.Error().
				Err(err).
				Str("uid", uid).
				Msg("Broadcast to user error")
		} else {
			count++
		}
	}

	log.Debug().
		Uint32("msgID", msgID).
		Int("count", count).
		Int("total", len(uids)).
		Msg("Message broadcasted to users")

	return nil
}

func (gw *Gateway) SendTO(uid string, msgID uint32, data []byte) error {
	ss := gw.sessionMgr.GetSessionByUID(uid)
	if ss == nil {
		return fmt.Errorf("session not found for uid: %s", uid)
	}

	conn := ss.GetConnection()
	if conn == nil {
		return fmt.Errorf("connection not found for uid: %s", uid)
	}

	packet := codec.NewPacket(msgID, data)
	encoded, err := gw.codec.Encode(packet)
	if err != nil {
		return fmt.Errorf("encode error: %w", err)
	}

	if err := conn.Write(encoded); err != nil {
		return fmt.Errorf("write error: %w", err)
	}

	log.Debug().Str("uid", uid).Uint32("msgType", msgID).Int("size", len(encoded)).Msg("Sending message to user")

	return nil
}

// GetProtocols 获取已启用的协议列表
func (gw *Gateway) GetProtocols() []string {
	return gw.protocolMgr.List()
}

// 启动 RPC 服务器
func (gw *Gateway) startRPCServer() error {
	gw.rpcServer = server.NewServer()
	plugin := &serverplugin.EtcdV3RegisterPlugin{
		ServiceAddress: "tcp@" + gw.cfg.Gate.GetGateRPCAddress(),
		EtcdServers:    gw.cfg.RPC.EtcdEndpoints,
		BasePath:       gw.cfg.RPC.BasePath,
		Metrics:        metrics.NewRegistry(),
		UpdateInterval: time.Minute,
		Options:        &store.Config{ConnectionTimeout: gw.cfg.RPC.Timeout, PersistConnection: true, Username: gw.cfg.RPC.UserName, Password: gw.cfg.RPC.Password},
	}
	if err := plugin.Start(); err != nil {
		return err
	}
	gw.rpcServer.Plugins.Add(plugin)

	// 注册通知服务
	notifyService := &NotifyPlayer{}
	err := gw.rpcServer.RegisterName("gateway", notifyService, "")
	if err != nil {
		return fmt.Errorf("register notify service failed: %w", err)
	}

	go func() {
		log.Info().Str("addr", gw.cfg.Gate.GetGateRPCAddress()).Msg("rpc server starting...")
		if err := gw.rpcServer.Serve("tcp", gw.cfg.Gate.GetGateRPCAddress()); err != nil {
			log.Fatal().Err(err).Msg("RPC server stopped with error")
		}
	}()

	return nil
}

// ========== 实现 EventHandler 接口 ==========

// OnConnect 连接建立
func (gw *Gateway) OnConnect(conn transmission.Connection) error {
	// 创建会话
	ss := gw.sessionMgr.CreateSession(conn.ID(), "")
	ss.SetConnection(conn)

	log.Info().
		Str("conn_id", conn.ID()).
		Str("protocol", conn.GetProtocol()).
		Str("remote", conn.RemoteAddr()).
		Msg("Connection established")

	return nil
}

// OnMessage 接收到消息
func (gw *Gateway) OnMessage(conn transmission.Connection, packet *codec.Packet) error {
	ss := gw.sessionMgr.GetSessionByConnID(conn.ID())
	if ss == nil {
		return fmt.Errorf("session not found")
	}

	// 更新会话活跃时间 - 使用原子操作
	ss.UpdateActive()

	// 执行中间件链
	gw.mu.RLock()
	middlewares := gw.middlewares
	gw.mu.RUnlock()

	for _, mw := range middlewares {
		ms, err := mw.ProcessMessage(gw.ctx, ss, packet)
		if err != nil || ms == nil {
			log.Error().Err(err).
				Str("connID", conn.ID()).
				Uint32("msgType", packet.Header.Type).
				Msg("Middleware processing error")
			if err == nil {
				err = fmt.Errorf("middleware returned nil message")
			}
			gw.sendError(conn, packet.Header.Seq, err.Error())
			return err

		}
	}

	// 执行具体的消息处理器
	startTime := time.Now()
	// 将消息转换为RPC请求
	req := &types.Req{
		ConnID:   conn.ID(),
		MsgType:  packet.Header.Type,
		Raw:      packet.Data,
		Metadata: 0,
	}
	response, err := gw.router.CallByMessageType(packet.Header.Type, req)
	duration := time.Since(startTime)

	if err != nil {
		gw.sendError(conn, packet.Header.Seq, err.Error())
		return err
	}

	// 发送响应
	if response != nil {
		gw.sendResponse(conn, response.Type, response.Seq, response.Raw)
	}

	log.Debug().
		Str("connID", conn.ID()).
		Uint32("msgType", packet.Header.Type).
		Dur("duration", duration).
		Msg("Message processed")

	return nil
}

// OnClose 连接关闭
func (gw *Gateway) OnClose(conn transmission.Connection, err error) {
	ss := gw.sessionMgr.GetSessionByConnID(conn.ID())
	if ss != nil {
		// 移除会话
		gw.sessionMgr.DestroySessionByUID(ss.UID)

		log.Info().
			Str("connID", conn.ID()).
			Str("uid", ss.UID).
			Str("protocol", conn.GetProtocol()).
			Err(err).
			Msg("Connection closed")
	}
}

// OnError 发生错误
func (gw *Gateway) OnError(conn transmission.Connection, err error) {
	log.Error().Err(err).
		Str("connID", conn.ID()).
		Str("protocol", conn.GetProtocol()).
		Msg("Connection error")
}

// sendResponse 发送响应
func (gw *Gateway) sendResponse(conn transmission.Connection, seq uint32, msgID uint32, data []byte) {
	response := codec.NewPacketWithSeq(msgID, seq, data)

	encoded, err := gw.codec.Encode(response)
	if err != nil {
		log.Error().Err(err).Msg("Encode error")
		return
	}

	if err := conn.Write(encoded); err != nil {
		log.Error().Err(err).Str("connID", conn.ID()).Msg("Write error")
	}
}

// sendError 发送错误响应
func (gw *Gateway) sendError(conn transmission.Connection, seq uint32, errMsg string) {
	errorData := []byte(errMsg)
	gw.sendResponse(conn, seq, 0xFFFF, errorData) // 使用特殊的错误消息ID
}

// GetGateway 获取 Gateway 单例实例
func GetGateway() *Gateway {
	instanceMu.RLock()
	defer instanceMu.RUnlock()
	return instance
}

// setGateway 设置 Gateway 单例实例（内部使用）
func setGateway(gw *Gateway) {
	instanceMu.Lock()
	defer instanceMu.Unlock()
	instance = gw
}
