package codec

import (
	"encoding/binary"
	"errors"
	"io"
)

// FrameCodec 帧编解码器，处理TCP粘包问题
type FrameCodec struct {
	// maxFrameSize 最大帧大小
	maxFrameSize int
}

// NewFrameCodec 创建帧编解码器
func NewFrameCodec(maxFrameSize int) *FrameCodec {
	if maxFrameSize <= 0 {
		maxFrameSize = MaxMessageSize
	}
	return &FrameCodec{
		maxFrameSize: maxFrameSize,
	}
}

// ReadFrame 从Reader中读取一个完整的帧
func (fc *FrameCodec) ReadFrame(reader io.Reader) ([]byte, error) {
	// 从池中获取长度缓冲区
	lengthBufPtr := globalPool.GetBytes()
	// 调整大小
	if cap(*lengthBufPtr) < 4 {
		*lengthBufPtr = make([]byte, 4)
	} else {
		*lengthBufPtr = (*lengthBufPtr)[:4]
	}
	lengthBytes := *lengthBufPtr

	if _, err := io.ReadFull(reader, lengthBytes); err != nil {
		globalPool.PutBytes(lengthBufPtr)
		return nil, err
	}

	// 解析帧长度
	frameLen := binary.BigEndian.Uint32(lengthBytes)

	// 检查帧大小
	if frameLen > uint32(fc.maxFrameSize) {
		return nil, errors.New("frame too large")
	}

	// 从池中获取帧数据缓冲区
	frameBufPtr := globalPool.GetBytes()
	// 调整大小
	if cap(*frameBufPtr) < int(frameLen) {
		*frameBufPtr = make([]byte, frameLen)
	} else {
		*frameBufPtr = (*frameBufPtr)[:frameLen]
	}
	frameData := *frameBufPtr

	if _, err := io.ReadFull(reader, frameData); err != nil {
		globalPool.PutBytes(frameBufPtr)
		return nil, err
	}

	// 创建结果副本，因为frameData会返回到池中
	result := make([]byte, frameLen)
	copy(result, frameData)

	// 归还帧缓冲区
	globalPool.PutBytes(frameBufPtr)

	return result, nil
}

// WriteFrame 将帧写入Writer
func (fc *FrameCodec) WriteFrame(writer io.Writer, data []byte) error {
	// 检查帧大小
	if len(data) > fc.maxFrameSize {
		return errors.New("frame too large")
	}

	// 从池中获取长度缓冲区
	lengthBufPtr := globalPool.GetBytes()
	// 调整大小
	if cap(*lengthBufPtr) < 4 {
		*lengthBufPtr = make([]byte, 4)
	} else {
		*lengthBufPtr = (*lengthBufPtr)[:4]
	}
	lengthBytes := *lengthBufPtr

	binary.BigEndian.PutUint32(lengthBytes, uint32(len(data)))

	// 写入长度
	if _, err := writer.Write(lengthBytes); err != nil {
		globalPool.PutBytes(lengthBufPtr)
		return err
	}

	// 归还长度缓冲区
	globalPool.PutBytes(lengthBufPtr)

	// 写入帧数据
	if _, err := writer.Write(data); err != nil {
		return err
	}

	return nil
}

// ReadFrameFromBuffer 从字节缓冲区中读取帧
// 返回：帧数据，剩余数据，是否完整，错误
func (fc *FrameCodec) ReadFrameFromBuffer(buffer []byte) ([]byte, []byte, bool, error) {
	// 检查是否有足够的数据读取长度
	if len(buffer) < 4 {
		return nil, buffer, false, nil
	}

	// 解析帧长度
	frameLen := binary.BigEndian.Uint32(buffer[0:4])

	// 检查帧大小
	if frameLen > uint32(fc.maxFrameSize) {
		return nil, buffer, false, errors.New("frame too large")
	}

	// 检查是否有完整的帧
	if len(buffer) < int(frameLen)+4 {
		return nil, buffer, false, nil
	}

	// 提取帧数据
	frameData := buffer[4 : frameLen+4]

	// 返回帧数据和剩余缓冲区
	return frameData, buffer[frameLen+4:], true, nil
}
