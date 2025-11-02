package connection

import "sync"

// ConnectionPool 连接池，用于复用 Connection 对象
type ConnectionPool struct {
	pool *sync.Pool
}

// NewConnectionPool 创建一个新的 ConnectionPool 实例
func NewConnectionPool() *ConnectionPool {
	return &ConnectionPool{
		pool: &sync.Pool{
			New: func() any {
				return &Connection{
					metadata: make(map[string]any),
				}
			},
		},
	}
}

// Get 从池中获取一个 Connection 对象
func (p *ConnectionPool) Get() *Connection {
	return p.pool.Get().(*Connection)
}

// Put 将一个 Connection 对象放回池中
func (p *ConnectionPool) Put(conn *Connection) {
	if conn == nil {
		return
	}

	// 清空但保留底层容量
	for k := range conn.metadata {
		delete(conn.metadata, k)
	}

	// 关闭相关资源
	if conn.cancel != nil {
		conn.cancel()
	}

	// 清空通道
	if conn.sendCh != nil {
		select {
		case <-conn.sendCh:
			// 尝试清空通道
		default:
			// 通道已空或无法清空
		}
	}

	p.pool.Put(conn)
}

// 全局连接池实例
var globalConnectionPool = NewConnectionPool()

// GetPooledConnection 从全局池获取连接
func GetPooledConnection() *Connection {
	return globalConnectionPool.Get()
}

// ReleaseConnection 释放连接到全局池
func ReleaseConnection(conn *Connection) {
	globalConnectionPool.Put(conn)
}
