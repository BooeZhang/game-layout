package codec

import (
	"sync/atomic"
	"time"
)

// MessageHeader 定义了消息头的结构
type MessageHeader struct {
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
	// Sequence 消息序列号
	Sequence uint32
	// MessageID 消息唯一标识（可选，只有在设置了FlagHasID标志时才有效）
	MessageID uint64
}

const (
	// MessageHeaderSize 消息头部大小（不包括可选的MessageID）
	MessageHeaderSize = 16
	// DefaultMagic 默认魔数
	DefaultMagic = 0x8765
	// MessageHeaderSizeWithID 带ID的消息头部大小
	MessageHeaderSizeWithID = 24
	// CurrentVersion 当前版本
	CurrentVersion = 1
	// MaxMessageSize 最大消息大小
	MaxMessageSize = 1024 * 1024 * 10 // 10MB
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

// 全局消息ID计数器
var globalMessageIDCounter atomic.Uint64

// GenerateMessageID 生成一个新的全局唯一消息ID
func GenerateMessageID() uint64 {
	return globalMessageIDCounter.Add(1)
}

type Message struct {
	// Header 消息头部
	Header MessageHeader
	// Data 消息数据
	Data []byte
	// ConnectionID 发送者连接ID
	ConnectionID string
	// Timestamp 消息时间戳
	Timestamp int64
	// Metadata 消息元数据
	Metadata map[string]any
}

// MessageOption 定义了用于配置消息的选项函数类型
type MessageOption func(*Message)

// WithID 设置消息需要唯一ID
func WithID() MessageOption {
	return func(m *Message) {
		m.SetFlag(FlagHasID)
		m.Header.MessageID = GenerateMessageID()
	}
}

// WithReliable 设置消息为可靠消息
func WithReliable() MessageOption {
	return func(m *Message) {
		m.SetFlag(FlagReliable)
	}
}

// WithMetadata 设置消息元数据
func WithMetadata(key string, value any) MessageOption {
	return func(m *Message) {
		m.Metadata[key] = value
	}
}

// NewMessage 创建一个新的消息
func NewMessage(msgType uint32, data []byte, options ...MessageOption) *Message {
	headerSize := MessageHeaderSize

	msg := &Message{
		Header: MessageHeader{
			Magic:    DefaultMagic,
			Version:  CurrentVersion,
			Flags:    0,
			Type:     msgType,                        // 设置消息类型
			Length:   uint32(len(data) + headerSize), // 计算消息长度
			Sequence: 0,                              // 序列号默认为0，可由发送方设置
		},
		Data:      data,
		Timestamp: time.Now().Unix(),
		Metadata:  make(map[string]any),
	}

	// 应用选项
	for _, option := range options {
		option(msg)
	}

	// 如果有ID，调整消息长度
	if msg.HasFlag(FlagHasID) {
		msg.Header.Length = uint32(len(data) + MessageHeaderSizeWithID)
	} else {
		msg.Header.Length = uint32(len(data) + MessageHeaderSize)
	}

	return msg
}

// GetID 获取消息ID，如果消息没有ID则返回0
func (m *Message) GetID() uint64 {
	if m.HasFlag(FlagHasID) {
		return m.Header.MessageID
	}
	return 0
}

// Size 返回消息大小
func (m *Message) Size() int {
	return int(m.Header.Length)
}

// SetFlag 设置消息标志位
func (m *Message) SetFlag(flag uint8) {
	m.Header.Flags |= flag
}

// HasFlag 检查消息是否有指定标志位
func (m *Message) HasFlag(flag uint8) bool {
	return (m.Header.Flags & flag) != 0
}

// ClearFlag 清除消息标志位
func (m *Message) ClearFlag(flag uint8) {
	m.Header.Flags &= ^flag
}

// IsHeartbeat 判断是否心跳包
func (m *Message) IsHeartbeat() bool {
	return m.HasFlag(FlagHeartbeat)
}

// IsAck 判断是否确认包
func (m *Message) IsAck() bool {
	return m.HasFlag(FlagAck)
}

// IsCompressed 判断是否压缩
func (m *Message) IsCompressed() bool {
	return m.HasFlag(FlagCompressed)
}

// IsEncrypted 判断是否加密
func (m *Message) IsEncrypted() bool {
	return m.HasFlag(FlagEncrypted)
}

// IsReliable 判断是否可靠消息
func (m *Message) IsReliable() bool {
	return m.HasFlag(FlagReliable)
}

// IsFragmented 判断是否分片消息
func (m *Message) IsFragmented() bool {
	return m.HasFlag(FlagFragmented)
}
