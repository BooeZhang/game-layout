package websocket

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"game-layout/pkg/config"
	"game-layout/pkg/gateway/transmission"
	"game-layout/pkg/log"

	"github.com/gorilla/websocket"
)

// Protocol WebSocket协议实现
type Protocol struct {
	config    *config.WSConfig
	handler   transmission.EventHandler
	codec     transmission.Codec
	upgrader  websocket.Upgrader
	server    *http.Server
	connIDGen uint64
	conns     sync.Map
	ctx       context.Context
	cancel    context.CancelFunc
}

// NewProtocol 创建WebSocket协议
func NewProtocol(cfg *config.WSConfig, handler transmission.EventHandler, codec transmission.Codec) *Protocol {
	if cfg == nil {
		cfg = config.DefaultWSConfig()
	}
	if err := cfg.Validate(); err != nil {
		log.Fatal().Err(err).Msg("Invalid WebSocket config")
	}

	ctx, cancel := context.WithCancel(context.Background())

	ws := &Protocol{
		config:  cfg,
		handler: handler,
		codec:   codec,
		upgrader: websocket.Upgrader{
			ReadBufferSize:    cfg.ReadBufferSize,
			WriteBufferSize:   cfg.WriteBufferSize,
			HandshakeTimeout:  cfg.HandshakeTimeout,
			EnableCompression: cfg.EnableCompression,
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		},
		ctx:    ctx,
		cancel: cancel,
	}

	if ws.upgrader.CheckOrigin == nil {
		ws.upgrader.CheckOrigin = func(r *http.Request) bool { return true }
	}

	return ws
}

// Name 实现 Protocol 接口
func (ws *Protocol) Name() string {
	return "websocket"
}

// GetConfig 实现 Protocol 接口
func (ws *Protocol) GetConfig() transmission.ProtocolConfig {
	return ws.config
}

// Start 实现 Protocol 接口
func (ws *Protocol) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc(ws.config.Path, ws.handleWebSocket)

	addr := fmt.Sprintf("%s:%d", ws.config.Addr, ws.config.Port)
	ws.server = &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	log.Info().
		Str("protocol", "websocket").
		Str("addr", addr).
		Str("path", ws.config.Path).
		Msg("Starting WebSocket protocol")

	go func() {
		if err := ws.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("WebSocket server error")
		}
	}()

	return nil
}

// Stop 实现 Protocol 接口
func (ws *Protocol) Stop(ctx context.Context) error {
	log.Info().Msg("Stopping WebSocket protocol")
	ws.cancel()

	// 关闭所有连接
	ws.conns.Range(func(key, value any) bool {
		conn := value.(*Connection)
		_ = conn.Close()
		return true
	})

	if ws.server != nil {
		return ws.server.Shutdown(ctx)
	}
	return nil
}

// 处理WebSocket连接
func (ws *Protocol) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	wsConn, err := ws.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Error().Err(err).Msg("WebSocket upgrade error")
		return
	}

	connID := atomic.AddUint64(&ws.connIDGen, 1)
	conn := NewConnection(wsConn, fmt.Sprintf("ws-%d", connID))
	ws.conns.Store(connID, conn)

	// 调用连接建立事件
	if err := ws.handler.OnConnect(conn); err != nil {
		log.Error().Err(err).Msg("OnConnect error")
		_ = conn.Close()
		return
	}

	log.Debug().
		Str("connID", conn.ID()).
		Str("remote", wsConn.RemoteAddr().String()).
		Msg("WebSocket connection opened")

	// 启动读循环
	go ws.readLoop(conn, connID)
}

// 读取循环
func (ws *Protocol) readLoop(conn *Connection, connID uint64) {
	defer func() {
		ws.conns.Delete(connID)
		ws.handler.OnClose(conn, nil)
		_ = conn.Close()
	}()

	for {
		select {
		case <-ws.ctx.Done():
			return
		default:
			messageType, data, err := conn.wsConn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					log.Warn().Err(err).Str("connID", conn.ID()).Msg("Unexpected WebSocket close")
				}
				ws.handler.OnError(conn, err)
				return
			}

			// 只处理二进制消息
			if messageType != websocket.BinaryMessage {
				log.Debug().Str("connID", conn.ID()).Int("type", messageType).Msg("Non-binary message ignored")
				continue
			}

			// 解码数据包
			packet, _, err := ws.codec.Decode(data)
			if err != nil {
				log.Error().Err(err).Str("connID", conn.ID()).Msg("Decode error")
				ws.handler.OnError(conn, err)
				continue
			}

			// 处理消息
			if err := ws.handler.OnMessage(conn, packet); err != nil {
				log.Error().Err(err).
					Str("connID", conn.ID()).
					Uint32("msgType", packet.Header.Type).
					Msg("OnMessage error")
				ws.handler.OnError(conn, err)
			}
		}
	}
}

// Connection WebSocket连接包装器
type Connection struct {
	wsConn   *websocket.Conn
	id       string
	protocol string
	ctx      context.Context
	writeMu  sync.Mutex
}

// NewConnection 创建WebSocket连接
func NewConnection(wsConn *websocket.Conn, id string) *Connection {
	return &Connection{
		wsConn:   wsConn,
		id:       id,
		protocol: "websocket",
		ctx:      context.Background(),
	}
}

// ID 返回连接ID
func (wc *Connection) ID() string { return wc.id }

// RemoteAddr 返回远程地址
func (wc *Connection) RemoteAddr() string { return wc.wsConn.RemoteAddr().String() }

// LocalAddr 返回本地地址
func (wc *Connection) LocalAddr() string { return wc.wsConn.LocalAddr().String() }

// GetProtocol 返回协议类型
func (wc *Connection) GetProtocol() string { return wc.protocol }

// Context 返回上下文
func (wc *Connection) Context() context.Context { return wc.ctx }

// SetContext 设置上下文
func (wc *Connection) SetContext(ctx context.Context) { wc.ctx = ctx }

// Close 关闭连接
func (wc *Connection) Close() error {
	return wc.wsConn.Close()
}

// SetDeadline 设置超时
func (wc *Connection) SetDeadline(t time.Time) error {
	if err := wc.wsConn.SetReadDeadline(t); err != nil {
		return err
	}
	return wc.wsConn.SetWriteDeadline(t)
}

// Write 写入数据
func (wc *Connection) Write(data []byte) error {
	wc.writeMu.Lock()
	defer wc.writeMu.Unlock()
	return wc.wsConn.WriteMessage(websocket.BinaryMessage, data)
}

// Read 读取数据
func (wc *Connection) Read() ([]byte, error) {
	_, data, err := wc.wsConn.ReadMessage()
	return data, err
}
