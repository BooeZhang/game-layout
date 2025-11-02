package codec

import (
	"sync/atomic"
)

// 全局消息ID计数器
var globalMessageIDCounter atomic.Uint64

// GenerateMessageID 生成一个新的全局唯一消息ID
func GenerateMessageID() uint64 {
	return globalMessageIDCounter.Add(1)
}

// PacketHeader 自定义数据包头结构
type PacketHeader struct {
	// Magic 魔数，用于验证消息格式
	Magic uint16
	// Version 协议版本
	Version uint8
	// Flags 消息标志位
	Flags uint8
	// Length 消息总长度（包括头部）
	Length uint32
	// Type 消息类型
	Type uint32
	// Seq 消息序列号
	Seq uint32
	// UniqueID 消息唯一标识（可选，只有在设置了FlagHasID标志时才有效）
	UniqueID uint64
}

const (
	// PacketHeaderSize 数据包头部大小（不包括可选的MessageID）
	PacketHeaderSize = 16
	// DefaultMagic 默认魔数
	DefaultMagic = 0x8765
	// PacketHeaderSizeWithID 带ID的数据包头部大小
	PacketHeaderSizeWithID = 24
	// CurrentVersion 当前版本
	CurrentVersion = 1
	// MaxPacketSize 最大数据包大小
	MaxPacketSize = 1024 * 1024 * 10 // 10MB
)

// 消息标志位定义
const (
	// FlagCompressed 压缩标志
	FlagCompressed uint8 = 1 << 0
	// FlagEncrypted 加密标志
	FlagEncrypted uint8 = 1 << 1
	// FlagHeartbeat 心跳标志
	FlagHeartbeat uint8 = 1 << 2
	// FlagAck 确认标志
	FlagAck uint8 = 1 << 3
	// FlagReliable 可靠消息标志
	FlagReliable uint8 = 1 << 4
	// FlagFragmented 分片消息标志
	FlagFragmented uint8 = 1 << 5
	// FlagHasID 消息包含唯一ID标志
	FlagHasID uint8 = 1 << 6
)

// Packet 自定义数据包结构
type Packet struct {
	// Header 数据包头部
	Header PacketHeader
	// ConnectionID 发送者连接ID
	ConnectionID string
	// Timestamp 数据包时间戳
	Timestamp int64
	// Data 数据包数据
	Data []byte
}

// PacketOption 定义了用于配置数据包的选项函数类型
type PacketOption func(*Packet)

// WithID 设置数据包需要唯一ID
func WithID() PacketOption {
	return func(m *Packet) {
		m.SetFlag(FlagHasID)
		m.Header.UniqueID = GenerateMessageID()
	}
}

// WithReliable 设置数据包为可靠消息
func WithReliable() PacketOption {
	return func(m *Packet) {
		m.SetFlag(FlagReliable)
	}
}

// WithCompressed 设置数据包为压缩消息
func WithCompressed() PacketOption {
	return func(m *Packet) {
		m.SetFlag(FlagCompressed)
	}
}

// WithEncrypted 设置数据包为加密消息
func WithEncrypted() PacketOption {
	return func(m *Packet) {
		m.SetFlag(FlagEncrypted)
	}
}

// WithConnectionID 设置连接ID
func WithConnectionID(connID string) PacketOption {
	return func(m *Packet) {
		m.ConnectionID = connID
	}
}

// NewPacket 创建一个新的数据包（使用全局对象池）
func NewPacket(msgType uint32, data []byte, options ...PacketOption) *Packet {
	return GetGlobalPool().NewPacket(msgType, data, options...)
}

// NewPacketWithSeq 创建带序列号的数据包（使用全局对象池）
func NewPacketWithSeq(msgType uint32, seq uint32, data []byte, options ...PacketOption) *Packet {
	return GetGlobalPool().NewPacketWithSeq(msgType, seq, data, options...)
}

// NewHeartbeatPacket 创建心跳包（使用全局对象池）
func NewHeartbeatPacket() *Packet {
	return GetGlobalPool().NewHeartbeatPacket()
}

// NewAckPacket 创建确认包（使用全局对象池）
func NewAckPacket(seq uint32) *Packet {
	return GetGlobalPool().NewAckPacket(seq)
}

// Release 释放数据包到对象池
func (m *Packet) Release() {
	GetGlobalPool().PutPacket(m)
}

// Reset 重置数据包到初始状态
func (m *Packet) Reset() {
	m.Header = PacketHeader{
		Magic:   DefaultMagic,
		Version: CurrentVersion,
	}
	m.ConnectionID = ""
	m.Timestamp = 0

	// 清空数据但保留容量
	if m.Data != nil {
		m.Data = m.Data[:0]
	}
}

// HeaderSize 返回消息头大小
func (m *Packet) HeaderSize() int {
	if m.HasFlag(FlagHasID) {
		return PacketHeaderSizeWithID
	}
	return PacketHeaderSize
}

// GetUniqueID 返回消息唯一ID
func (m *Packet) GetUniqueID() uint64 {
	if m.HasFlag(FlagHasID) {
		return m.Header.UniqueID
	}
	return 0
}

// Size 返回消息大小
func (m *Packet) Size() int {
	return int(m.Header.Length)
}

// SetFlag 设置消息标志位
func (m *Packet) SetFlag(flag uint8) {
	m.Header.Flags |= flag
}

// HasFlag 检查消息是否有指定标志位
func (m *Packet) HasFlag(flag uint8) bool {
	return (m.Header.Flags & flag) != 0
}

// ClearFlag 清除消息标志位
func (m *Packet) ClearFlag(flag uint8) {
	m.Header.Flags &= ^flag
}

// IsHeartbeat 判断是否心跳包
func (m *Packet) IsHeartbeat() bool {
	return m.HasFlag(FlagHeartbeat)
}

// IsAck 判断是否确认包
func (m *Packet) IsAck() bool {
	return m.HasFlag(FlagAck)
}

// IsCompressed 判断是否压缩
func (m *Packet) IsCompressed() bool {
	return m.HasFlag(FlagCompressed)
}

// IsEncrypted 判断是否加密
func (m *Packet) IsEncrypted() bool {
	return m.HasFlag(FlagEncrypted)
}

// IsReliable 判断是否可靠消息
func (m *Packet) IsReliable() bool {
	return m.HasFlag(FlagReliable)
}

// IsFragmented 判断是否分片消息
func (m *Packet) IsFragmented() bool {
	return m.HasFlag(FlagFragmented)
}

// AppendData 追加数据到数据包
func (m *Packet) AppendData(data []byte) {
	m.Data = append(m.Data, data...)
	m.Header.Length = uint32(m.HeaderSize() + len(m.Data))
}

// SetData 设置数据包数据
func (m *Packet) SetData(data []byte) {
	// 如果容量足够，复用
	if cap(m.Data) >= len(data) {
		m.Data = m.Data[:len(data)]
		copy(m.Data, data)
	} else {
		m.Data = make([]byte, len(data))
		copy(m.Data, data)
	}
	m.Header.Length = uint32(m.HeaderSize() + len(m.Data))
}

// Validate 验证数据包
func (m *Packet) Validate() error {
	if m.Header.Magic != DefaultMagic {
		return ErrInvalidMagicNumber
	}
	if m.Header.Length > MaxPacketSize {
		return ErrInvalidMessageLength
	}
	expectedLength := uint32(m.HeaderSize() + len(m.Data))
	if m.Header.Length != expectedLength {
		return ErrInvalidMessageLength
	}
	return nil
}
