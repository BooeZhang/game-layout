package network

import (
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"game-layout/pkg/log"
	"game-layout/pkg/network/codec"
	"game-layout/pkg/network/connection"
	"game-layout/pkg/network/listener"
	"game-layout/pkg/network/protocol"
)

// Manager 网络管理器，负责监听器和连接的生命周期管理
type Manager struct {
	// 监听器列表
	listeners []listener.Listener
	// 连接管理
	connections sync.Map
	// 停止信号
	stopCh chan struct{}
	// 等待组
	wg sync.WaitGroup
	// 协议处理器映射
	protocolHandlers map[protocol.Protocol]protocol.ProtocolHandler
	// 连接选项
	connOptions *connection.ConnectionOptions
	// 消息处理器
	messageHandler connection.MessageHandler
	// IP连接计数
	ipConnections     map[string]int
	ipConnectionsLock sync.RWMutex
}

// NewManager 创建网络管理器
func NewManager() *Manager {
	return &Manager{
		listeners:        make([]listener.Listener, 0),
		stopCh:           make(chan struct{}),
		protocolHandlers: make(map[protocol.Protocol]protocol.ProtocolHandler),
		connOptions:      connection.DefaultConnectionOptions(),
		messageHandler:   &defaultMessageHandler{},
		ipConnections:    make(map[string]int),
	}
}

// 默认的消息处理器实现
type defaultMessageHandler struct{}

func (h *defaultMessageHandler) OnMessage(conn *connection.Connection, msg *codec.Message) {
	// 默认只打印日志，不做实际处理
	log.Debug().
		Str("connID", conn.ID()).
		Uint32("msgType", msg.Header.Type).
		Int("dataLen", len(msg.Data)).
		Msg("received message")
}

// SetMessageHandler 设置消息处理器
func (m *Manager) SetMessageHandler(handler connection.MessageHandler) {
	m.messageHandler = handler

	// 为现有连接设置处理器
	m.connections.Range(func(_, value any) bool {
		conn := value.(*connection.Connection)
		conn.SetMessageHandler(handler)
		return true
	})
}

func (m *Manager) AddListener(l listener.Listener) {
	// 设置监听器的网络管理器接口
	if slices.Index(m.listeners, l) != -1 {
		return
	}
	m.listeners = append(m.listeners, l)
}

// AddConnection 添加连接
func (m *Manager) AddConnection(conn *connection.Connection) {
	// 从连接中获取远程地址
	remoteAddr := conn.GetRemoteIP()
	ip := extractIP(remoteAddr)

	// 检查IP连接数限制
	if !m.CheckIPConnectionLimit(ip) {
		log.Warn().
			Str("connID", conn.ID()).
			Str("ip", ip).
			Int("maxConnectionsPerIP", m.GetMaxConnectionsPerIP()).
			Msg("connection rejected: max connections per IP exceeded")
		conn.Close()
		return
	}

	// 增加IP连接计数
	m.IncrementIPConnectionCount(ip)

	// 设置消息处理器
	conn.SetMessageHandler(m.messageHandler)
	// 添加到连接管理
	m.connections.Store(conn.ID(), conn)
	log.Info().Str("connID", conn.ID()).Str("protocol", string(conn.Protocol())).Msg("connection added")
}

// RemoveConnection 移除连接
func (m *Manager) RemoveConnection(connID string) {
	if conn, ok := m.connections.LoadAndDelete(connID); ok {
		log.Info().Str("connID", connID).Msg("connection removed")
		// 减少IP连接计数
		ip := extractIP(conn.(*connection.Connection).GetRemoteIP())
		m.DecrementIPConnectionCount(ip)
		// 关闭连接
		conn.(*connection.Connection).Close()
	}
}

// GetConnection 获取连接
func (m *Manager) GetConnection(connID string) (*connection.Connection, bool) {
	if conn, ok := m.connections.Load(connID); ok {
		return conn.(*connection.Connection), true
	}
	return nil, false
}

// SetConnectionOptions 设置连接选项
func (m *Manager) SetConnectionOptions(options *connection.ConnectionOptions) {
	m.connOptions = options
}

// GetConnectionOptions 获取连接选项
func (m *Manager) GetConnectionOptions() *connection.ConnectionOptions {
	return m.connOptions
}

// Start 启动网络管理器
func (m *Manager) Start() error {
	// 启动所有监听器
	for _, l := range m.listeners {
		if err := l.Start(); err != nil {
			return err
		}
	}

	// 启动连接管理协程
	m.wg.Add(1)
	go m.manageConnections()

	log.Info().Int("listeners", len(m.listeners)).Msg("network manager started")
	return nil
}

// Stop 停止网络管理器
func (m *Manager) Stop() error {
	close(m.stopCh)

	// 停止所有监听器
	for _, l := range m.listeners {
		if err := l.Stop(); err != nil {
			log.Error().Err(err).Msg("error stopping listener")
		}
	}

	// 关闭所有连接
	m.connections.Range(func(key, value any) bool {
		conn := value.(*connection.Connection)
		conn.Close()
		return true
	})

	// 等待所有协程退出
	m.wg.Wait()
	log.Info().Msg("network manager stopped")
	return nil
}

// manageConnections 管理连接的协程
func (m *Manager) manageConnections() {
	defer m.wg.Done()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			// 检查空闲连接
			m.checkIdleConnections()
		}
	}
}

// checkIdleConnections 检查并关闭空闲连接
func (m *Manager) checkIdleConnections() {
	idleTimeout := time.Duration(m.connOptions.IdleTimeout) * time.Second
	var idleCount int

	m.connections.Range(func(key, value any) bool {
		conn := value.(*connection.Connection)
		if conn.IsIdle(idleTimeout) {
			log.Info().
				Str("connID", conn.ID()).
				Dur("idleTime", time.Since(conn.LastActive())).
				Msg("closing idle connection")
			conn.Close()
			m.connections.Delete(key)
			idleCount++
		}
		return true
	})

	if idleCount > 0 {
		log.Info().Int("count", idleCount).Msg("closed idle connections")
	}
}

// GetConnectionCount 获取连接数量
func (m *Manager) GetConnectionCount() int {
	var count int
	m.connections.Range(func(_, _ any) bool {
		count++
		return true
	})
	return count
}

// BroadcastMessage 广播消息给所有连接
func (m *Manager) BroadcastMessage(msgType uint32, data []byte) {
	m.connections.Range(func(_, value any) bool {
		conn := value.(*connection.Connection)
		msg := codec.NewMessage(msgType, data)
		conn.SendMessage(msg)
		return true
	})
}

// SendTO 发送消息到指定连接
func (m *Manager) SendTO(msgType uint32, connID string, data []byte) {
	if conn, ok := m.GetConnection(connID); ok {
		conn.SendData(msgType, data)
	}
}

// GetMaxConnectionsPerIP 获取单IP最大连接数
func (m *Manager) GetMaxConnectionsPerIP() int {
	m.ipConnectionsLock.RLock()
	defer m.ipConnectionsLock.RUnlock()
	return m.connOptions.MaxConnectionsPerIP
}

// CheckIPConnectionLimit 检查IP连接数是否超过限制
func (m *Manager) CheckIPConnectionLimit(ip string) bool {
	// 如果未设置限制，直接返回true
	if m.GetMaxConnectionsPerIP() <= 0 {
		return true
	}

	m.ipConnectionsLock.RLock()
	count := m.ipConnections[ip]
	m.ipConnectionsLock.RUnlock()

	return count < m.connOptions.MaxConnectionsPerIP
}

// IncrementIPConnectionCount 增加IP连接计数
func (m *Manager) IncrementIPConnectionCount(ip string) {
	m.ipConnectionsLock.Lock()
	defer m.ipConnectionsLock.Unlock()
	m.ipConnections[ip]++
}

// DecrementIPConnectionCount 减少IP连接计数
func (m *Manager) DecrementIPConnectionCount(ip string) {
	m.ipConnectionsLock.Lock()
	defer m.ipConnectionsLock.Unlock()

	if m.ipConnections[ip] > 0 {
		m.ipConnections[ip]--
	}

	// 如果计数为0，删除该IP的记录
	if m.ipConnections[ip] == 0 {
		delete(m.ipConnections, ip)
	}
}

// GetIPConnectionCount 获取IP当前连接数
func (m *Manager) GetIPConnectionCount(ip string) int {
	m.ipConnectionsLock.RLock()
	defer m.ipConnectionsLock.RUnlock()
	return m.ipConnections[ip]
}

// extractIP 从地址中提取IP
func extractIP(addr string) string {
	// 对于TCP/UDP地址，格式通常是 IP:端口
	host, _, err := net.SplitHostPort(addr)
	if err == nil {
		return host
	}

	// 如果解析失败，尝试直接返回地址
	// 去除可能的IPv6地址中的[]
	return strings.TrimPrefix(strings.TrimSuffix(addr, "]"), "[")
}
