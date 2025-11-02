package types

import "github.com/gogo/protobuf/proto"

// Req rpc服务请求
type Req struct {
	ConnID   string // 连接ID
	UID      string // 用户ID
	MsgType  uint32 // 消息类型
	Seq      uint32 // 消息序列号
	Raw      []byte // 消息数据
	Metadata uint32 // 元数据位掩码
}

// Resp rpc服务响应
type Resp struct {
	Raw  []byte // 响应数据
	Seq  uint32 // 响应序列号
	Type uint32 // 响应消息类型
	Code int8   // 状态码
	Msg  string // 错误消息
}

// 元数据位掩码常量
const (
	MetaNone     uint32 = 0      // 无特殊元数据
	MetaAuth     uint32 = 1 << 0 // 需要认证
	MetaCompress uint32 = 1 << 1 // 数据已压缩（外部可选）
	MetaEncrypt  uint32 = 1 << 2 // 数据已加密（外部可选）
	MetaUrgent   uint32 = 1 << 3 // 紧急消息
)

// ResponseCode 响应码
const (
	CodeSuccess int8 = 0 // 成功
	CodeError   int8 = 1 // 错误
	CodeRetry   int8 = 2 // 重试
)

// SetMetadata 设置元数据标志
func (r *Req) SetMetadata(flag uint32) {
	r.Metadata |= flag
}

// HasMetadata 检查是否包含指定元数据
func (r *Req) HasMetadata(flag uint32) bool {
	return r.Metadata&flag != 0
}

// Bind 将请求数据绑定到目标结构体
func (r *Req) Bind(target proto.Message) error {
	if len(r.Raw) == 0 {
		return nil // 空数据不进行绑定
	}
	return proto.Unmarshal(r.Raw, target)
}

// SetMessage 将一个 proto.Message 序列化写入请求（用于内部构造或转发）
func (r *Req) SetMessage(msg proto.Message) error {
	b, err := proto.Marshal(msg)
	if err != nil {
		return err
	}
	r.Raw = b
	return nil
}

// IsSuccess 检查响应是否成功
func (r *Resp) IsSuccess() bool {
	return r.Code == CodeSuccess
}

// SetError 设置错误响应
func (r *Resp) SetError(code int8, msg string) {
	r.Code = code
	r.Msg = msg
}

// DecodeMessage 反序列化响应 Raw 到目标 proto.Message
func (r *Resp) DecodeMessage(target proto.Message) error {
	if len(r.Raw) == 0 {
		return nil
	}
	return proto.Unmarshal(r.Raw, target)
}

// SetMessage 将业务响应对象序列化
func (r *Resp) SetMessage(msg proto.Message) error {
	b, err := proto.Marshal(msg)
	if err != nil {
		r.Code = CodeError
		r.Msg = "marshal failed: " + err.Error()
		return err
	}
	r.Raw = b
	if r.Code == 0 {
		r.Code = CodeSuccess
		r.Msg = "ok"
	}
	return nil
}

// NotifyRequest 发送给网关/推送服务的请求结构
type NotifyRequest struct {
	PlayerIDs []string
	MsgType   uint32
	Raw       []byte
	Broadcast bool
	From      string
}

// NotifyReply 网关/推送服务的响应结构
type NotifyReply struct {
	Success bool
	Message string
}
