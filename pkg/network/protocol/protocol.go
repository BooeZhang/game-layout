package protocol

import (
	"net"

	"game-layout/pkg/network/codec"
)

// Protocol 网络协议
type Protocol string

const (
	ProtocolTCP       Protocol = "tcp"
	ProtocolWebSocket Protocol = "websocket"
	ProtocolKCP       Protocol = "kcp"
	ProtocolQUIC      Protocol = "quic"
)

type ProtocolConnection interface {
	// ReadMessage 读取消息
	ReadMessage() ([]byte, error)
	// WriteMessage 写入消息
	WriteMessage(data []byte) error
	// Close 关闭连接
	Close() error
	// RemoteAddr 远程地址
	RemoteAddr() net.Addr
	// LocalAddr 本地地址
	LocalAddr() net.Addr
	// SetOption 设置连接选项
	SetOption(key string, value any) error
	// GetOption 获取连接选项
	GetOption(key string) (any, bool)
}

type ProtocolHandler interface {
	// HandleConnection 负责获取 net.Conn 并将其转换为特定于协议的连接，然后处理其生命周期
	HandleConnection(conn net.Conn, onConnect func(pConn ProtocolConnection)) error
	// GetCodec 获取协议使用的编解码器
	GetCodec() *codec.MessageCodec
	// GetName 获取协议名称
	GetName() Protocol
}
