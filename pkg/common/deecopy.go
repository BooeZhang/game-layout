package common

import (
	"bytes"
	"encoding/gob"
)

// DeepCopy 通过 gob 序列化和反序列化实现深拷贝。
//
// 参数:
//
//	dst: 目标对象的指针，拷贝的结果将存入其中。
//	src: 源对象，需要被拷贝的对象。
//
// 返回:
//
//	error: 如果在编码或解码过程中发生错误，则返回错误信息。
//
// 注意:
//   - dst 和 src 必须是 gob 可编码的类型。
//   - 对于接口类型，需要提前使用 gob.Register 注册具体的实现类型。
//   - 无法拷贝函数、通道等类型。
func DeepCopy(dst, src any) error {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(src); err != nil {
		return err
	}
	return gob.NewDecoder(bytes.NewReader(buf.Bytes())).Decode(dst)
}
