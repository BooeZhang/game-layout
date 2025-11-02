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
	packetPool *sync.Pool
	bytesPool  *sync.Pool
}

func NewPool() *Pool {
	return &Pool{
		packetPool: &sync.Pool{
			New: func() any {
				return &Packet{}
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

func (p *Pool) GetPacket(options ...PacketOption) *Packet {
	packet := p.packetPool.Get().(*Packet)
	packet.Reset()

	// 应用选项
	for _, opt := range options {
		opt(packet)
	}
	return packet
}

// PutPacket 将数据包对象放回池中
func (p *Pool) PutPacket(packet *Packet) {
	if packet == nil {
		return
	}

	// 清空数据但保留底层容量
	if cap(packet.Data) > 0 && cap(packet.Data) <= 64*1024 { // 64KB限制
		packet.Data = packet.Data[:0]
	} else {
		packet.Data = nil
	}

	p.packetPool.Put(packet)
}

// NewPacket 从池中获取并初始化一个新的数据包
func (p *Pool) NewPacket(msgType uint32, data []byte, options ...PacketOption) *Packet {
	packet := p.GetPacket(options...)
	packet.Header.Type = msgType
	// 设置数据
	if len(data) > 0 {
		packet.SetData(data)
	} else {
		packet.Header.Length = uint32(packet.HeaderSize())
	}

	return packet
}

// NewPacketWithSeq 从池中获取并创建带序列号的数据包
func (p *Pool) NewPacketWithSeq(msgType uint32, seq uint32, data []byte, options ...PacketOption) *Packet {
	packet := p.NewPacket(msgType, data, options...)
	packet.Header.Seq = seq
	return packet
}

// NewHeartbeatPacket 从池中获取并创建心跳包
func (p *Pool) NewHeartbeatPacket() *Packet {
	packet := p.GetPacket(func(pkt *Packet) {
		pkt.SetFlag(FlagHeartbeat)
	})
	packet.Header.Type = 0
	packet.Header.Length = uint32(packet.HeaderSize())
	return packet
}

// NewAckPacket 从池中获取并创建确认包
func (p *Pool) NewAckPacket(seq uint32) *Packet {
	packet := p.GetPacket(func(pkt *Packet) {
		pkt.SetFlag(FlagAck)
	})
	packet.Header.Type = 0
	packet.Header.Seq = seq
	packet.Header.Length = uint32(packet.HeaderSize())
	return packet
}

// GetBytes 从池中获取字节缓冲区
func (p *Pool) GetBytes() *[]byte {
	buf := p.bytesPool.Get().(*[]byte)
	*buf = (*buf)[:0] // 清空但保留容量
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

// GetBytesWithCapacity 从池中获取指定容量的字节缓冲区
func (p *Pool) GetBytesWithCapacity(capacity int) *[]byte {
	buf := p.GetBytes()
	if cap(*buf) < capacity {
		*buf = make([]byte, 0, capacity)
	}
	return buf
}

// GetGlobalPool 获取全局池
func GetGlobalPool() *Pool {
	return globalPool
}
