package transmission

import (
	"context"
	"time"

	"game-layout/pkg/gateway/codec"
)

// Protocol 协议接口
type Protocol interface {
	// Name 返回协议名称
	Name() string

	// Start 启动协议服务
	Start(ctx context.Context) error

	// Stop 停止协议服务
	Stop(ctx context.Context) error

	// GetConfig 获取协议配置
	GetConfig() ProtocolConfig
}

// ProtocolConfig 协议配置接口
type ProtocolConfig interface {
	GetAddr() string
	GetPort() int
	Validate() error
}

// Connection 连接抽象接口
type Connection interface {
	// ID 返回连接唯一标识
	ID() string

	// RemoteAddr 返回远程地址
	RemoteAddr() string

	// LocalAddr 返回本地地址
	LocalAddr() string

	// Read 读取数据
	Read() ([]byte, error)

	// Write 写入数据
	Write(data []byte) error

	// Close 关闭连接
	Close() error

	// SetDeadline 设置超时时间
	SetDeadline(t time.Time) error

	// Context 获取上下文
	Context() context.Context

	// SetContext 设置上下文
	SetContext(ctx context.Context)

	// GetProtocol 获取协议类型
	GetProtocol() string
}

// EventHandler 事件处理器接口
type EventHandler interface {
	// OnConnect 连接建立
	OnConnect(conn Connection) error

	// OnMessage 接收到消息
	OnMessage(conn Connection, packet *codec.Packet) error

	// OnClose 连接关闭
	OnClose(conn Connection, err error)

	// OnError 发生错误
	OnError(conn Connection, err error)
}

// Codec 编解码器接口
type Codec interface {
	// Encode 编码数据包
	Encode(packet *codec.Packet) ([]byte, error)

	// Decode 解码数据包，返回数据包和已消费的字节数
	Decode(data []byte) (*codec.Packet, int, error)
}
