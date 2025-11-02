package codec

import (
	"sync"
)

// 全局池管理器实例
var globalPool *Pool

// 初始化全局池管理器
func init() {
	globalPool = NewPool()
}

type Pool struct {
	messagePool *sync.Pool
	bytesPool   *sync.Pool
}

func NewPool() *Pool {
	return &Pool{
		messagePool: &sync.Pool{
			New: func() any {
				return &Message{
					Metadata: make(map[string]any),
				}
			},
		},
		bytesPool: &sync.Pool{
			New: func() any {
				b := make([]byte, 0, 4096) // 初始容量4KB
				return &b
			},
		},
	}
}

func (p *Pool) GetMessage(options ...MessageOption) *Message {
	msg := p.messagePool.Get().(*Message)
	msg.Timestamp = 0
	msg.ConnectionID = ""
	msg.Header = MessageHeader{
		Magic:   DefaultMagic,
		Version: CurrentVersion,
	}
	// 如果Data不为nil但容量为0，重新分配一个适当大小的切片
	if msg.Data != nil && cap(msg.Data) == 0 {
		msg.Data = nil
	}
	// 清空但不释放Metadata
	for k := range msg.Metadata {
		delete(msg.Metadata, k)
	}
	// 应用选项
	for _, opt := range options {
		opt(msg)
	}
	return msg
}

// PutMessage 将消息对象放回池中
func (p *Pool) PutMessage(msg *Message) {
	if msg == nil {
		return
	}

	// 清空数据但保留底层容量
	if cap(msg.Data) > 0 {
		msg.Data = msg.Data[:0]
	}
	p.messagePool.Put(msg)
}

// GetBytes 从池中获取字节缓冲区
func (p *Pool) GetBytes() *[]byte {
	buf := p.bytesPool.Get().(*[]byte)
	return buf
}

// PutBytes 将字节缓冲区放回池中
func (p *Pool) PutBytes(buf *[]byte) {
	if buf == nil {
		return
	}

	// 清空但保留容量，避免内存泄露
	*buf = (*buf)[:0]

	// 如果缓冲区太大，不放回池中
	if cap(*buf) <= 64*1024 { // 64KB限制
		p.bytesPool.Put(buf)
	}
}

// GetGlobalPool 获取全局池
func GetGlobalPool() *Pool {
	return globalPool
}
