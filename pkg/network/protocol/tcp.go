package protocol

import (
	"net"
	"sync"

	"game-layout/pkg/network/codec"
)

// TCPConnection 实现了 ProtocolConnection 接口，表示一个 TCP 连接
type TCPConnection struct {
	conn       net.Conn          // 底层网络连接
	frameCodec *codec.FrameCodec // 帧编解码器
	options    map[string]any    // 连接选项
	mu         sync.RWMutex      // 保护 options
}

// NewTCPConnection 创建一个新的 TCPConnection 实例
func NewTCPConnection(conn net.Conn) *TCPConnection {
	return &TCPConnection{
		conn:       conn,
		frameCodec: codec.NewFrameCodec(codec.MaxMessageSize),
		options:    make(map[string]any),
	}
}

// ReadMessage 读取消息
func (c *TCPConnection) ReadMessage() ([]byte, error) {
	// 使用帧编解码器读取消息
	return c.frameCodec.ReadFrame(c.conn)
}

// WriteMessage 写入消息
func (c *TCPConnection) WriteMessage(data []byte) error {
	// 使用帧编解码器写入消息
	return c.frameCodec.WriteFrame(c.conn, data)
}

// Close 关闭连接
func (c *TCPConnection) Close() error {
	return c.conn.Close()
}

// RemoteAddr 获取远程地址
func (c *TCPConnection) RemoteAddr() net.Addr {
	return c.conn.RemoteAddr()
}

// LocalAddr 获取本地地址
func (c *TCPConnection) LocalAddr() net.Addr {
	return c.conn.LocalAddr()
}

// SetOption 设置连接选项
func (c *TCPConnection) SetOption(key string, value any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.options[key] = value
	return nil
}

// GetOption 获取连接选项
func (c *TCPConnection) GetOption(key string) (any, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	val, ok := c.options[key]
	return val, ok
}

// TCPHandler TCP协议处理器
type TCPHandler struct {
	codec *codec.MessageCodec
}

// NewTCPHandler 创建新的TCP协议处理器
func NewTCPHandler(options ...codec.Option) *TCPHandler {
	return &TCPHandler{
		codec: codec.NewMessageCodec(options...),
	}
}

// HandleConnection 处理连接
func (h *TCPHandler) HandleConnection(conn net.Conn, onConnect func(pConn ProtocolConnection)) error {
	tcpConn := NewTCPConnection(conn)

	// 设置TCP相关选项
	_ = conn.(*net.TCPConn).SetNoDelay(true)
	_ = conn.(*net.TCPConn).SetKeepAlive(true)

	// 处理连接
	onConnect(tcpConn)
	return nil
}

// GetCodec 获取编解码器
func (h *TCPHandler) GetCodec() *codec.MessageCodec {
	return h.codec
}

// GetName 获取协议名称
func (h *TCPHandler) GetName() Protocol {
	return ProtocolTCP
}
