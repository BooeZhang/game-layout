package kcp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"game-layout/pkg/config"
	"game-layout/pkg/gateway/codec"
	"game-layout/pkg/gateway/transmission"
	"game-layout/pkg/log"

	"github.com/xtaci/kcp-go"
)

// Protocol KCP协议实现
type Protocol struct {
	config    *config.KCPConfig
	handler   transmission.EventHandler
	codec     transmission.Codec
	listener  *kcp.Listener
	connIDGen uint64
	conns     sync.Map
	ctx       context.Context
	cancel    context.CancelFunc
}

// NewProtocol 创建KCP协议
func NewProtocol(cfg *config.KCPConfig, handler transmission.EventHandler, codec transmission.Codec) *Protocol {
	if cfg == nil {
		cfg = config.DefaultKCPConfig()
	}
	if err := cfg.Validate(); err != nil {
		log.Fatal().Err(err).Msg("Invalid KCP config")
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &Protocol{
		config:  cfg,
		handler: handler,
		codec:   codec,
		ctx:     ctx,
		cancel:  cancel,
	}
}

// Name 实现 Protocol 接口
func (kp *Protocol) Name() string {
	return "kcp"
}

// GetConfig 实现 Protocol 接口
func (kp *Protocol) GetConfig() transmission.ProtocolConfig {
	return kp.config
}

// Start 实现 Protocol 接口
func (kp *Protocol) Start(ctx context.Context) error {
	addr := fmt.Sprintf("%s:%d", kp.config.Addr, kp.config.Port)

	log.Info().
		Str("protocol", "kcp").
		Str("addr", addr).
		Int("data_shards", kp.config.DataShards).
		Int("parity_shards", kp.config.ParityShards).
		Msg("Starting KCP protocol")

	var err error
	kp.listener, err = kcp.ListenWithOptions(
		addr,
		nil, // 使用默认的 block cipher
		kp.config.DataShards,
		kp.config.ParityShards,
	)
	if err != nil {
		return fmt.Errorf("failed to start KCP listener: %w", err)
	}

	// 启动接受连接的协程
	go kp.acceptLoop()

	return nil
}

// Stop 实现 Protocol 接口
func (kp *Protocol) Stop(ctx context.Context) error {
	log.Info().Msg("Stopping KCP protocol")
	kp.cancel()

	// 关闭所有连接
	kp.conns.Range(func(key, value interface{}) bool {
		conn := value.(*Connection)
		conn.Close()
		return true
	})

	if kp.listener != nil {
		return kp.listener.Close()
	}
	return nil
}

// acceptLoop 接受连接循环
func (kp *Protocol) acceptLoop() {
	for {
		select {
		case <-kp.ctx.Done():
			return
		default:
			kcpConn, err := kp.listener.AcceptKCP()
			if err != nil {
				if kp.ctx.Err() != nil {
					return
				}
				log.Error().Err(err).Msg("KCP accept error")
				continue
			}

			// 设置KCP参数
			kcpConn.SetNoDelay(
				kp.config.NoDelay,
				kp.config.Interval,
				kp.config.Resend,
				kp.config.NoCongestion,
			)
			kcpConn.SetWindowSize(kp.config.SendWindowSize, kp.config.RecvWindowSize)
			kcpConn.SetMtu(kp.config.MTU)
			kcpConn.SetStreamMode(true)

			connID := atomic.AddUint64(&kp.connIDGen, 1)
			conn := NewConnection(kcpConn, fmt.Sprintf("kcp-%d", connID))
			kp.conns.Store(connID, conn)

			// 调用连接建立事件
			if err := kp.handler.OnConnect(conn); err != nil {
				log.Error().Err(err).Msg("OnConnect error")
				conn.Close()
				continue
			}

			log.Debug().
				Str("conn_id", conn.ID()).
				Str("remote", kcpConn.RemoteAddr().String()).
				Msg("KCP connection opened")

			// 启动读循环
			go kp.readLoop(conn, connID)
		}
	}
}

// 读取循环
func (kp *Protocol) readLoop(conn *Connection, connID uint64) {
	defer func() {
		kp.conns.Delete(connID)
		kp.handler.OnClose(conn, nil)
		conn.Close()
	}()

	buffer := make([]byte, kp.config.BufferSize)
	var accumulated []byte

	for {
		select {
		case <-kp.ctx.Done():
			return
		default:
			n, err := conn.kcpConn.Read(buffer)
			if err != nil {
				log.Error().Err(err).Str("conn_id", conn.ID()).Msg("KCP read error")
				kp.handler.OnError(conn, err)
				return
			}

			accumulated = append(accumulated, buffer[:n]...)

			// 尝试解码数据包
			for len(accumulated) > 0 {
				packet, consumed, err := kp.codec.Decode(accumulated)
				if err != nil {
					if errors.Is(err, codec.ErrInvalidMessageLength) {
						break
					}
					log.Error().Err(err).Str("conniD", conn.ID()).Msg("Decode error")
					kp.handler.OnError(conn, err)
					return
				}

				// 处理消息
				if err := kp.handler.OnMessage(conn, packet); err != nil {
					log.Error().Err(err).
						Str("connID", conn.ID()).
						Uint32("msgType", packet.Header.Type).
						Msg("OnMessage error")
					kp.handler.OnError(conn, err)
				}

				accumulated = accumulated[consumed:]
			}
		}
	}
}

// Connection KCP连接包装器
type Connection struct {
	kcpConn  *kcp.UDPSession
	id       string
	protocol string
	ctx      context.Context
	writeMu  sync.Mutex
}

// NewConnection 创建KCP连接
func NewConnection(kcpConn *kcp.UDPSession, id string) *Connection {
	return &Connection{
		kcpConn:  kcpConn,
		id:       id,
		protocol: "kcp",
		ctx:      context.Background(),
	}
}

// ID 返回连接ID
func (kc *Connection) ID() string { return kc.id }

// RemoteAddr 返回远程地址
func (kc *Connection) RemoteAddr() string { return kc.kcpConn.RemoteAddr().String() }

// LocalAddr 返回本地地址
func (kc *Connection) LocalAddr() string { return kc.kcpConn.LocalAddr().String() }

// GetProtocol 返回协议类型
func (kc *Connection) GetProtocol() string { return kc.protocol }

// Context 返回上下文
func (kc *Connection) Context() context.Context { return kc.ctx }

// SetContext 设置上下文
func (kc *Connection) SetContext(ctx context.Context) { kc.ctx = ctx }

// Close 关闭连接
func (kc *Connection) Close() error { return kc.kcpConn.Close() }

// SetDeadline 设置超时
func (kc *Connection) SetDeadline(t time.Time) error {
	if err := kc.kcpConn.SetReadDeadline(t); err != nil {
		return err
	}
	return kc.kcpConn.SetWriteDeadline(t)
}

// Write 写入数据
func (kc *Connection) Write(data []byte) error {
	kc.writeMu.Lock()
	defer kc.writeMu.Unlock()
	_, err := kc.kcpConn.Write(data)
	return err
}

// Read 读取数据
func (kc *Connection) Read() ([]byte, error) {
	buffer := make([]byte, 4096)
	n, err := kc.kcpConn.Read(buffer)
	if err != nil {
		return nil, err
	}
	return buffer[:n], nil
}
