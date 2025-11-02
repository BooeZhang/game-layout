package connection

import (
	"context"
	"encoding/base64"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"game-layout/pkg/log"
	"game-layout/pkg/network/codec"
	"game-layout/pkg/network/protocol"

	"github.com/spf13/cast"
)

var nextID atomic.Uint64

type Connection struct {
	id             string                      // 连接ID
	protocol       protocol.Protocol           // 协议类型
	pConn          protocol.ProtocolConnection // 底层协议连接
	ctx            context.Context             // 连接上下文
	cancel         context.CancelFunc          // 用于取消连接
	sendCh         chan *codec.Message         // 发送消息通道
	codec          *codec.MessageCodec         // 消息编解码器
	wg             sync.WaitGroup              // 用于等待读写协程退出
	metadata       map[string]any              // 连接元数据
	lastActive     time.Time                   // 最后活跃时间
	sendBuffer     int                         // 发送缓冲区大小
	mu             sync.Mutex                  // 保护元数据和最后活跃时间
	maxMsgSize     int                         // 最大消息大小
	idleTimeout    int                         // 空闲超时时间(秒)
	closed         atomic.Bool                 // 连接是否已关闭
	messageHandler MessageHandler
}

// ConnectionOptions 连接选项
type ConnectionOptions struct {
	SendBufferSize      int // 发送缓冲区大小
	MaxMessageSize      int // 最大消息大小
	IdleTimeout         int // 空闲超时时间(秒)
	MaxConnectionsPerIP int // 每个IP的最大连接数 0 表示不限制
}

// DefaultConnectionOptions 返回默认连接选项
func DefaultConnectionOptions() *ConnectionOptions {
	return &ConnectionOptions{
		SendBufferSize: 256,             // 发送缓冲区大小
		MaxMessageSize: 1024 * 1024 * 3, // 3MB
		IdleTimeout:    300,             // 5分钟
	}
}

// MessageHandler 消息处理接口
type MessageHandler interface {
	OnMessage(conn *Connection, msg *codec.Message)
}

// NewConnection 创建新连接
func NewConnection(pConn protocol.ProtocolConnection, protocol protocol.Protocol, code *codec.MessageCodec, options *ConnectionOptions) *Connection {
	id := nextID.Add(1)
	ctx, cancel := context.WithCancel(context.Background())

	if options == nil {
		options = DefaultConnectionOptions()
	}

	conn := &Connection{
		id:          cast.ToString(id),
		protocol:    protocol,
		pConn:       pConn,
		ctx:         ctx,
		cancel:      cancel,
		sendCh:      make(chan *codec.Message, options.SendBufferSize),
		codec:       code,
		metadata:    make(map[string]any),
		lastActive:  time.Now(),
		sendBuffer:  options.SendBufferSize,
		maxMsgSize:  options.MaxMessageSize,
		idleTimeout: options.IdleTimeout,
	}

	return conn
}

// ID 返回连接ID
func (c *Connection) ID() string {
	return c.id
}

// Protocol 返回连接协议
func (c *Connection) Protocol() protocol.Protocol {
	return c.protocol
}

// UpdateLastActive 更新最后活跃时间
func (c *Connection) UpdateLastActive() {
	c.mu.Lock()
	c.lastActive = time.Now()
	c.mu.Unlock()
}

// LastActive 获取最后活跃时间
func (c *Connection) LastActive() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastActive
}

// Init 初始化连接对象（从池中获取后需要调用此方法）
func (c *Connection) Init(pConn protocol.ProtocolConnection, protocol protocol.Protocol, code *codec.MessageCodec, options *ConnectionOptions) {
	id := nextID.Add(1)
	ctx, cancel := context.WithCancel(context.Background())

	if options == nil {
		options = DefaultConnectionOptions()
	}

	// 重置连接状态
	c.id = cast.ToString(id)
	c.protocol = protocol
	c.pConn = pConn
	c.ctx = ctx
	c.cancel = cancel
	// 如果发送通道不存在或容量不匹配，创建新的
	if c.sendCh == nil || cap(c.sendCh) != options.SendBufferSize {
		c.sendCh = make(chan *codec.Message, options.SendBufferSize)
	}
	c.codec = code
	// 清空元数据但保留底层map
	for k := range c.metadata {
		delete(c.metadata, k)
	}
	c.lastActive = time.Now()
	c.sendBuffer = options.SendBufferSize
	c.maxMsgSize = options.MaxMessageSize
	c.idleTimeout = options.IdleTimeout
	c.closed.Store(false)
}

// Done 返回连接关闭的channel
func (c *Connection) Done() <-chan struct{} {
	return c.ctx.Done()
}

// Close 关闭连接
func (c *Connection) Close() {
	if c.closed.CompareAndSwap(false, true) {
		c.cancel()
		if err := c.pConn.Close(); err != nil {
			log.Error().Err(err).Msg("failed to close protocol connection")
		}

		// 清空发送通道中的消息
		for len(c.sendCh) > 0 {
			msg := <-c.sendCh
			codec.GetGlobalPool().PutMessage(msg)
		}
	}
}

// ReadMessage 读取消息
func (c *Connection) ReadMessage() (*codec.Message, error) {
	data, err := c.pConn.ReadMessage()
	if err != nil {
		return nil, err
	}

	// 更新最后活跃时间
	c.UpdateLastActive()

	// 检查是否为 base64 编码
	decoded := data
	if len(data) > 0 {
		// 尝试 base64 解码
		b64Buf := make([]byte, base64.StdEncoding.DecodedLen(len(data)))
		n, b64err := base64.StdEncoding.Decode(b64Buf, data)
		if b64err == nil && n > 0 {
			decoded = b64Buf[:n]
		}
	}

	// 解码消息
	msg, err := c.codec.Decode(decoded, c.id)
	if err != nil {
		return nil, err
	}

	return msg, nil
}

// WriteMessage 直接发送消息
func (c *Connection) WriteMessage(msg *codec.Message) error {
	// 编码消息
	data, err := c.codec.Encode(msg)
	if err != nil {
		return err
	}

	// 写入协议连接
	err = c.pConn.WriteMessage(data)
	if err == nil {
		// 更新最后活跃时间
		c.UpdateLastActive()
	}
	return err
}

// SendMessage 发送消息（将消息放入发送队列）
func (c *Connection) SendMessage(msg *codec.Message) {
	if c.closed.Load() {
		log.Warn().Str("connID", c.id).Msg("connection closed, message dropped")
		codec.GetGlobalPool().PutMessage(msg)
		return
	}

	select {
	case c.sendCh <- msg:
	case <-c.ctx.Done():
		codec.GetGlobalPool().PutMessage(msg)
	default:
		log.Warn().Str("connID", c.id).Msg("send buffer full, message dropped")
		codec.GetGlobalPool().PutMessage(msg)
	}
}

// SendData 发送二进制数据
func (c *Connection) SendData(msgType uint32, data []byte) {
	msg := codec.NewMessage(msgType, data)
	c.SendMessage(msg)
}

// SetMetadata 设置元数据
func (c *Connection) SetMetadata(key string, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.metadata[key] = value
}

// GetMetadata 获取元数据
func (c *Connection) GetMetadata(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	val, ok := c.metadata[key]
	return val, ok
}

// IsIdle 检查连接是否空闲超时
func (c *Connection) IsIdle(timeout time.Duration) bool {
	return time.Since(c.LastActive()) > timeout
}

// GetRemoteIP 获取连接的远程IP地址
func (c *Connection) GetRemoteIP() string {
	addr := c.pConn.RemoteAddr()
	if tcpAddr, ok := addr.(*net.TCPAddr); ok {
		return tcpAddr.IP.String()
	}
	return addr.String()
}

// IsClosed 检查连接是否已关闭
func (c *Connection) IsClosed() bool {
	return c.closed.Load()
}

// SendHeartbeat 发送心跳包
func (c *Connection) SendHeartbeat() {
	msg := codec.NewMessage(0, nil)
	msg.SetFlag(codec.FlagHeartbeat)
	c.SendMessage(msg)
}

// SetMessageHandler 设置消息处理器
func (c *Connection) SetMessageHandler(handler MessageHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.messageHandler = handler
}

// readLoop 读取消息循环
func (c *Connection) readLoop() {
	defer c.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			log.Error().Interface("recover", r).Str("connID", c.id).Msg("read loop panic")
		}
	}()

	for {
		select {
		case <-c.ctx.Done():
			return
		default:
			msg, err := c.ReadMessage()
			if err != nil {
				log.Error().Err(err).Str("connID", c.id).Msg("failed to read message")
				// c.Close()
				return
			}

			// 调用回调处理消息
			if c.messageHandler != nil {
				// 包装在recover中以防处理器panic
				func() {
					defer func() {
						if r := recover(); r != nil {
							log.Error().
								Interface("recover", r).
								Str("connID", c.id).
								Uint32("msgType", msg.Header.Type).
								Msg("message handler panic")
						}
					}()
					c.messageHandler.OnMessage(c, msg)
				}()
			}

			// 释放消息对象
			codec.GetGlobalPool().PutMessage(msg)
		}
	}
}

// writeLoop 写入消息循环
func (c *Connection) writeLoop() {
	defer c.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			log.Error().Interface("recover", r).Str("connID", c.id).Msg("write loop panic")
		}
	}()

	for {
		select {
		case msg := <-c.sendCh:
			if err := c.WriteMessage(msg); err != nil {
				log.Error().Err(err).Str("connID", c.id).Msg("failed to write message")
				codec.GetGlobalPool().PutMessage(msg)
				c.Close()
				return
			}
			codec.GetGlobalPool().PutMessage(msg)
		case <-c.ctx.Done():
			return
		}
	}
}

// Start 启动连接处理
func (c *Connection) Start() {
	c.closed.Store(false)
	// 启动读写循环
	c.wg.Add(2)
	go c.readLoop()
	go c.writeLoop()
}
