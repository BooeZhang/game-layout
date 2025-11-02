package tcp

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/panjf2000/gnet/v2/pkg/pool/goroutine"

	"game-layout/pkg/config"
	"game-layout/pkg/gateway/codec"
	"game-layout/pkg/gateway/transmission"
	"game-layout/pkg/log"

	"github.com/panjf2000/gnet/v2"
)

// Protocol TCP协议实现
type Protocol struct {
	*gnet.BuiltinEventEngine
	pool      *goroutine.Pool
	config    *config.TCPConfig
	handler   transmission.EventHandler
	codec     transmission.Codec
	eng       gnet.Engine
	connIDGen uint64
	ctx       context.Context
	cancel    context.CancelFunc
}

// NewProtocol 创建TCP协议
func NewProtocol(cfg *config.TCPConfig, handler transmission.EventHandler, codec transmission.Codec) *Protocol {
	if cfg == nil {
		cfg = config.DefaultTCPConfig()
	}
	if err := cfg.Validate(); err != nil {
		log.Fatal().Err(err).Msg("Invalid TCP config")
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &Protocol{
		BuiltinEventEngine: &gnet.BuiltinEventEngine{},
		pool:               goroutine.Default(),
		config:             cfg,
		handler:            handler,
		codec:              codec,
		ctx:                ctx,
		cancel:             cancel,
	}
}

// Name 实现 Protocol 接口
func (tp *Protocol) Name() string {
	return "tcp"
}

// GetConfig 实现 Protocol 接口
func (tp *Protocol) GetConfig() transmission.ProtocolConfig {
	return tp.config
}

// Start 实现 Protocol 接口
func (tp *Protocol) Start(ctx context.Context) error {
	addr := fmt.Sprintf("tcp://:%d", tp.config.Port)
	log.Info().
		Str("protocol", "tcp").
		Str("addr", addr).
		Bool("multicore", tp.config.Multicore).
		Int("event_loops", tp.config.NumEventLoop).
		Msg("Starting TCP protocol")

	go func() {
		opts := []gnet.Option{
			gnet.WithMulticore(tp.config.Multicore),
			gnet.WithReusePort(tp.config.ReusePort),
			gnet.WithTCPKeepAlive(tp.config.TCPKeepAlive),
			gnet.WithReadBufferCap(tp.config.ReadBufferSize),
			gnet.WithWriteBufferCap(tp.config.WriteBufferSize),
		}

		if tp.config.NumEventLoop > 0 {
			opts = append(opts, gnet.WithNumEventLoop(tp.config.NumEventLoop))
		}

		err := gnet.Run(tp, addr, opts...)
		if err != nil {
			log.Error().Err(err).Msg("TCP protocol error")
		}
	}()

	return nil
}

// Stop 实现 Protocol 接口
func (tp *Protocol) Stop(ctx context.Context) error {
	log.Info().Msg("Stopping TCP protocol")
	tp.cancel()
	tp.pool.Release()
	return tp.eng.Stop(ctx)
}

// OnBoot 引擎启动时触发
func (tp *Protocol) OnBoot(eng gnet.Engine) gnet.Action {
	tp.eng = eng
	log.Info().
		Str("protocol", "tcp").
		Str("addr", tp.config.Addr).
		Int("port", tp.config.Port).
		Msg("TCP protocol engine started")
	return gnet.None
}

// OnOpen 连接建立时触发
func (tp *Protocol) OnOpen(c gnet.Conn) ([]byte, gnet.Action) {
	connID := atomic.AddUint64(&tp.connIDGen, 1)
	conn := NewConnection(c, fmt.Sprintf("tcp-%d", connID))
	c.SetContext(conn)

	if err := tp.handler.OnConnect(conn); err != nil {
		log.Error().Err(err).Str("remote", c.RemoteAddr().String()).Msg("OnConnect error")
		return nil, gnet.Close
	}

	log.Debug().
		Str("conn_id", conn.ID()).
		Str("remote", c.RemoteAddr().String()).
		Msg("TCP connection opened")

	return nil, gnet.None
}

// OnClose 连接关闭时触发
func (tp *Protocol) OnClose(c gnet.Conn, err error) gnet.Action {
	conn, ok := c.Context().(transmission.Connection)
	if !ok {
		return gnet.None
	}

	tp.handler.OnClose(conn, err)

	log.Debug().
		Str("conn_id", conn.ID()).
		Str("remote", c.RemoteAddr().String()).
		Err(err).
		Msg("TCP connection closed")

	return gnet.None
}

// OnTraffic 接收数据时触发
func (tp *Protocol) OnTraffic(c gnet.Conn) gnet.Action {
	conn, ok := c.Context().(transmission.Connection)
	if !ok {
		return gnet.Close
	}

	for {
		// 读取所有可用数据
		data, err := c.Next(-1)
		if err != nil {
			tp.handler.OnError(conn, err)
			return gnet.Close
		}

		if len(data) == 0 {
			break
		}

		// 解码数据包
		packet, consumed, err := tp.codec.Decode(data)
		if err != nil {
			if errors.Is(err, codec.ErrInvalidMessageLength) {
				break // 等待更多数据
			}
			log.Error().Err(err).Str("connID", conn.ID()).Msg("Decode error")
			tp.handler.OnError(conn, err)
			return gnet.Close
		}

		// 2. 将阻塞任务提交到协程池
		_ = tp.pool.Submit(func() {
			// 这里是可能在后台并发执行的阻塞操作
			// 处理消息
			if err := tp.handler.OnMessage(conn, packet); err != nil {
				log.Error().Err(err).
					Str("connID", conn.ID()).
					Uint32("msgType", packet.Header.Type).
					Msg("OnMessage error")
				tp.handler.OnError(conn, err)
			}
		})

		// 如果还有剩余数据，移动读指针
		if consumed < len(data) {
			continue
		} else {
			break
		}
	}

	return gnet.None
}

// Connection TCP连接包装器
type Connection struct {
	conn     gnet.Conn
	id       string
	protocol string
	ctx      context.Context
}

// NewConnection 创建TCP连接
func NewConnection(conn gnet.Conn, id string) *Connection {
	return &Connection{
		conn:     conn,
		id:       id,
		protocol: "tcp",
		ctx:      context.Background(),
	}
}

// ID 返回连接ID
func (tc *Connection) ID() string { return tc.id }

// RemoteAddr 返回远程地址
func (tc *Connection) RemoteAddr() string { return tc.conn.RemoteAddr().String() }

// LocalAddr 返回本地地址
func (tc *Connection) LocalAddr() string { return tc.conn.LocalAddr().String() }

// GetProtocol 返回协议类型
func (tc *Connection) GetProtocol() string { return tc.protocol }

// Context 返回上下文
func (tc *Connection) Context() context.Context { return tc.ctx }

// SetContext 设置上下文
func (tc *Connection) SetContext(ctx context.Context) { tc.ctx = ctx }

// Close 关闭连接
func (tc *Connection) Close() error { return tc.conn.Close() }

// SetDeadline 设置超时
func (tc *Connection) SetDeadline(t time.Time) error { return nil }

// Write 写入数据
func (tc *Connection) Write(data []byte) error {
	return tc.conn.AsyncWrite(data, nil)
}

// Read 读取数据
func (tc *Connection) Read() ([]byte, error) {
	return tc.conn.Next(-1)
}
