package listener

import (
	"sync"

	"game-layout/pkg/network/codec"
	"game-layout/pkg/network/connection"
	"game-layout/pkg/network/protocol"
)

// NetworkManager 网络管理器接口，避免循环引用
type NetworkManager interface {
	AddConnection(conn *connection.Connection)
	RemoveConnection(id string)
	GetConnectionOptions() *connection.ConnectionOptions
}

type Listener interface {
	// Start 启动监听器
	Start() error
	// Stop 停止监听器
	Stop() error
	// GetProtocol 获取协议类型
	GetProtocol() protocol.Protocol
}

// BaseListener 提供了监听器的基本实现
type BaseListener struct {
	protocol        protocol.Protocol        // 协议类型
	address         string                   // 监听地址
	manager         NetworkManager           // 网络管理器接口，避免循环引用
	wg              sync.WaitGroup           // 等待组
	stopCh          chan struct{}            // 停止通道
	protocolHandler protocol.ProtocolHandler // 添加协议处理器
}

// NewBaseListener 创建一个新的 BaseListener 实例
func NewBaseListener(protocol protocol.Protocol, address string, protocolHandler protocol.ProtocolHandler, manager NetworkManager) *BaseListener {
	return &BaseListener{
		protocol:        protocol,
		address:         address,
		manager:         manager,
		protocolHandler: protocolHandler,
		stopCh:          make(chan struct{}),
	}
}

// GetProtocol 获取协议类型
func (b *BaseListener) GetProtocol() protocol.Protocol {
	return b.protocol
}

// Stop 停止监听器
func (b *BaseListener) Stop() error {
	close(b.stopCh)
	b.wg.Wait()
	return nil
}

// onConnect 处理协议连接，由协议处理器调用
func (b *BaseListener) onConnect(pConn protocol.ProtocolConnection) {
	b.wg.Add(1)
	defer b.wg.Done()

	// 获取连接配置选项
	options := b.manager.GetConnectionOptions()

	// 获取协议编解码器
	var codecInstance *codec.MessageCodec
	if b.protocolHandler != nil {
		codecInstance = b.protocolHandler.GetCodec()
	} else {
		// 如果没有协议处理器，使用默认编解码器
		codecInstance = codec.NewMessageCodec()
	}

	// 创建并初始化连接
	conn := connection.GetPooledConnection()
	conn.Init(pConn, b.protocol, codecInstance, options)
	b.manager.AddConnection(conn)
	defer func() {
		b.manager.RemoveConnection(conn.ID())
		connection.ReleaseConnection(conn)

	}()

	// 启动消息读写循环 (内部会将消息路由到 MessageRouter)
	conn.Start()

	// 等待连接关闭
	<-conn.Done()
}
