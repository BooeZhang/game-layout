package protocol

import (
	"fmt"
	"net"
	"net/http"
	"sync"

	"game-layout/pkg/network/codec"

	"github.com/gorilla/websocket"
)

// WebSocketConnection 实现了 ProtocolConnection 接口，表示一个 WebSocket 连接
type WebSocketConnection struct {
	conn    *websocket.Conn // 底层WebSocket连接
	options map[string]any  // 连接选项
	mu      sync.RWMutex    // 保护 options
}

// NewWebSocketConnection 创建一个新的 WebSocketConnection 实例
func NewWebSocketConnection(conn *websocket.Conn) *WebSocketConnection {
	return &WebSocketConnection{
		conn:    conn,
		options: make(map[string]any),
	}
}

// ReadMessage 读取消息
func (c *WebSocketConnection) ReadMessage() ([]byte, error) {
	_, msg, err := c.conn.ReadMessage()
	return msg, err
}

// WriteMessage 写入消息
func (c *WebSocketConnection) WriteMessage(data []byte) error {
	return c.conn.WriteMessage(websocket.BinaryMessage, data)
}

// Close 关闭连接
func (c *WebSocketConnection) Close() error {
	return c.conn.Close()
}

// RemoteAddr 获取远程地址
func (c *WebSocketConnection) RemoteAddr() net.Addr {
	return c.conn.RemoteAddr()
}

// LocalAddr 获取本地地址
func (c *WebSocketConnection) LocalAddr() net.Addr {
	return c.conn.LocalAddr()
}

// SetOption 设置连接选项
func (c *WebSocketConnection) SetOption(key string, value any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.options[key] = value
	return nil
}

// GetOption 获取连接选项
func (c *WebSocketConnection) GetOption(key string) (any, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	val, ok := c.options[key]
	return val, ok
}

// WebSocketHandler 实现了 ProtocolHandler 接口，处理 WebSocket 连接
type WebSocketHandler struct {
	upgrader  websocket.Upgrader  // 用于升级HTTP连接到WebSocket
	codec     *codec.MessageCodec // 消息编解码器
	onConnect func(pConn ProtocolConnection)
}

func NewWebSocketHandler(options ...codec.Option) *WebSocketHandler {
	return &WebSocketHandler{
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return true // 允许所有来源，生产环境应该限制
			},
		},
		codec: codec.NewMessageCodec(options...),
	}
}

// WithOnConnect 可选：设置连接回调，链式调用
func (h *WebSocketHandler) WithOnConnect(fn func(pConn ProtocolConnection)) *WebSocketHandler {
	h.onConnect = fn
	return h
}

// HandleConnection 处理连接 - WebSocket不直接使用此方法
func (h *WebSocketHandler) HandleConnection(conn net.Conn, onConnect func(pConn ProtocolConnection)) error {
	// WebSocket 监听器不直接使用此方法,作为监听器处理 HTTP 服务器和升级过程
	return fmt.Errorf("WebSocketHandler.HandleConnection should not be called directly")
}

// GetCodec 获取编解码器
func (h *WebSocketHandler) GetCodec() *codec.MessageCodec {
	return h.codec
}

// GetName 获取协议名称
func (h *WebSocketHandler) GetName() Protocol {
	return ProtocolWebSocket
}

// 统一的 HTTP 入口：由 listeners 直接注册到 mux
func (h *WebSocketHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	wsConn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn := NewWebSocketConnection(wsConn)
	if h.onConnect != nil {
		h.onConnect(conn)
		return
	}
	_ = conn.Close() // 无处理回调则关闭，避免泄漏
}
