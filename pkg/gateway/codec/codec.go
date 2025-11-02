package codec

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"time"

	"game-layout/pkg/log"
)

var (
	ErrInvalidMessageFormat = errors.New("invalid message format")
	ErrInvalidMagicNumber   = errors.New("invalid magic number")
	ErrInvalidMessageLength = errors.New("invalid message length")
	ErrDecompressionFailed  = errors.New("failed to decompress data")
	ErrDecryptionFailed     = errors.New("failed to decrypt data")
)

// PacketCodec 提供了数据包的编解码功能
type PacketCodec struct {
	// compressionThreshold 压缩阈值（字节）
	compressionThreshold int
	// enableEncryption 是否启用加密
	enableEncryption bool
	// encryptionKey 加密密钥
	encryptionKey []byte
}

// Option 编解码器选项
type Option func(*PacketCodec)

// WithCompression 设置压缩阈值
func WithCompression(threshold int) Option {
	return func(c *PacketCodec) {
		c.compressionThreshold = threshold
	}
}

// WithEncryption 设置加密
func WithEncryption(key []byte) Option {
	return func(c *PacketCodec) {
		c.enableEncryption = true
		c.encryptionKey = key
	}
}

// NewPacketCodec 创建新的数据包编解码器
func NewPacketCodec(options ...Option) *PacketCodec {
	codec := &PacketCodec{
		compressionThreshold: 1024, // 默认1KB以上启用压缩
		enableEncryption:     false,
	}

	for _, option := range options {
		option(codec)
	}

	return codec
}

// Encode 编码数据包
func (c *PacketCodec) Encode(msg *Packet) ([]byte, error) {
	// 处理压缩
	if len(msg.Data) > c.compressionThreshold {
		compressedData, err := c.compressData(msg.Data)
		if err == nil && len(compressedData) < len(msg.Data) {
			msg.Data = compressedData
			msg.SetFlag(FlagCompressed)
			// 更新数据包长度
			msg.Header.Length = uint32(len(msg.Data) + PacketHeaderSize)
		}
	}

	// 处理加密
	if c.enableEncryption {
		encryptedData, err := c.encryptData(msg.Data)
		if err == nil {
			msg.Data = encryptedData
			msg.SetFlag(FlagEncrypted)
			// 更新数据包长度
			msg.Header.Length = uint32(len(msg.Data) + PacketHeaderSize)
		}
	}

	// 从池中获取缓冲区
	bufPtr := globalPool.GetBytes()
	needCap := int(msg.Header.Length)
	if cap(*bufPtr) < needCap {
		// 扩容
		*bufPtr = make([]byte, needCap)
	} else {
		// 调整切片长度
		*bufPtr = (*bufPtr)[:needCap]
	}
	buffer := *bufPtr

	// 写入头部
	binary.BigEndian.PutUint16(buffer[0:2], msg.Header.Magic)
	buffer[2] = msg.Header.Version
	buffer[3] = msg.Header.Flags
	binary.BigEndian.PutUint32(buffer[4:8], msg.Header.Length)
	binary.BigEndian.PutUint32(buffer[8:12], msg.Header.Type)
	binary.BigEndian.PutUint32(buffer[12:16], msg.Header.Seq)

	// 写入消息数据
	copy(buffer[PacketHeaderSize:], msg.Data)

	// 创建结果副本，因为buffer会返回到池中
	result := make([]byte, len(buffer))
	copy(result, buffer)

	// 归还缓冲区到池
	globalPool.PutBytes(bufPtr)

	return result, nil
}

// Decode 解码数据包
func (c *PacketCodec) Decode(data []byte) (*Packet, int, error) {
	// 检查数据长度是否足够包含完整的包头
	if len(data) < PacketHeaderSize {
		return nil, 0, ErrInvalidMessageLength // 数据不完整，等待更多数据
	}

	// 读取头部
	header := PacketHeader{
		Magic:   binary.BigEndian.Uint16(data[0:2]),
		Version: data[2],
		Flags:   data[3],
		Length:  binary.BigEndian.Uint32(data[4:8]),
		Type:    binary.BigEndian.Uint32(data[8:12]),
		Seq:     binary.BigEndian.Uint32(data[12:16]),
	}

	// 验证魔数
	if header.Magic != DefaultMagic {
		return nil, 0, ErrInvalidMagicNumber
	}

	// 检查是否有完整的数据包
	if uint32(len(data)) < header.Length {
		return nil, 0, ErrInvalidMessageLength // 数据不完整，等待更多数据
	}

	// 验证长度合理性
	if header.Length < PacketHeaderSize {
		return nil, 0, ErrInvalidMessageLength
	}

	// 读取数据包数据
	packetData := data[PacketHeaderSize:header.Length]

	// 从对象池获取数据包对象
	msg := globalPool.GetPacket()
	msg.Header = header
	// 如果Data容量足够，重用它，否则分配新的
	if cap(msg.Data) >= len(packetData) {
		msg.Data = msg.Data[:len(packetData)]
		copy(msg.Data, packetData)
	} else {
		// 复制数据而不是直接引用，避免外部修改影响池化对象
		msg.Data = make([]byte, len(packetData))
		copy(msg.Data, packetData)
	}
	msg.Timestamp = time.Now().Unix()

	// 处理解密
	if msg.IsEncrypted() && c.enableEncryption {
		decryptedData, err := c.decryptData(msg.Data)
		if err != nil {
			globalPool.PutPacket(msg) // 错误情况下释放数据包回池
			return nil, 0, err
		}
		msg.Data = decryptedData
		msg.ClearFlag(FlagEncrypted)
	}

	// 处理解压
	if msg.IsCompressed() {
		decompressedData, err := c.decompressData(msg.Data)
		if err != nil {
			globalPool.PutPacket(msg) // 错误情况下释放消息回池
			return nil, 0, err
		}
		msg.Data = decompressedData
		msg.ClearFlag(FlagCompressed)
	}

	// 返回数据包和已消费的字节数
	return msg, int(header.Length), nil
}

// compressData 压缩数据
func (c *PacketCodec) compressData(data []byte) ([]byte, error) {
	// 使用临时缓冲区
	bufPtr := globalPool.GetBytes()
	buf := bytes.NewBuffer(*bufPtr)
	buf.Reset()

	writer := zlib.NewWriter(buf)
	if _, err := writer.Write(data); err != nil {
		globalPool.PutBytes(bufPtr)
		return nil, err
	}

	if err := writer.Close(); err != nil {
		globalPool.PutBytes(bufPtr)
		return nil, err
	}

	// 创建结果副本
	result := make([]byte, buf.Len())
	copy(result, buf.Bytes())

	// 归还缓冲区
	globalPool.PutBytes(bufPtr)

	return result, nil
}

// decompressData 解压数据
func (c *PacketCodec) decompressData(data []byte) ([]byte, error) {
	reader, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer func(reader io.ReadCloser) {
		if err := reader.Close(); err != nil {
			log.Error().Err(err).Msg("reader close error")
		}
	}(reader)

	// 使用临时缓冲区
	bufPtr := globalPool.GetBytes()
	buf := bytes.NewBuffer(*bufPtr)
	buf.Reset()

	_, err = io.Copy(buf, reader)
	if err != nil {
		globalPool.PutBytes(bufPtr)
		return nil, err
	}

	// 创建结果副本
	result := make([]byte, buf.Len())
	copy(result, buf.Bytes())

	// 归还缓冲区
	globalPool.PutBytes(bufPtr)

	return result, nil
}

// encryptData 加密数据
func (c *PacketCodec) encryptData(data []byte) ([]byte, error) {
	// 简单的异或加密，实际项目中应使用更安全的加密算法
	result := make([]byte, len(data))
	for i, b := range data {
		result[i] = b ^ c.encryptionKey[i%len(c.encryptionKey)]
	}
	return result, nil
}

// decryptData 解密数据
func (c *PacketCodec) decryptData(data []byte) ([]byte, error) {
	// 简单的异或解密，实际项目中应使用更安全的解密算法
	result := make([]byte, len(data))
	for i, b := range data {
		result[i] = b ^ c.encryptionKey[i%len(c.encryptionKey)]
	}
	return result, nil
}
