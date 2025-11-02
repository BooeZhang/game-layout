package network

import (
	"game-layout/pkg/network/codec"
	"game-layout/pkg/network/connection"
)

// MessageHandler 定义了处理网络消息的接口
type MessageHandler interface {
	// OnMessage 处理接收到的消息
	OnMessage(conn *connection.Connection, msg *codec.Message)
}

// DefaultMessageHandler 默认的消息处理实现
type DefaultMessageHandler struct{}

// OnMessage 默认的消息处理方法
func (h *DefaultMessageHandler) OnMessage(conn *connection.Connection, msg *codec.Message) {
	// 默认实现为空，可以被上层服务覆盖
}
