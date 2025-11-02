package messagebus

// Handler 定义了消息处理函数的类型
type Handler func(topic string, msg interface{})

// MessageBus 定义了消息总线的接口
type MessageBus interface {
    // Publish 发布消息到指定主题
    Publish(topic string, msg interface{}) error
    
    // Subscribe 订阅主题，返回订阅ID
    Subscribe(topic string, handler Handler) (string, error)
    
    // Unsubscribe 通过订阅ID取消订阅
    Unsubscribe(topic string, subscriptionID string) error
    
    // Close 关闭消息总线
    Close() error
    
    // HasTopic 检查主题是否存在
    HasTopic(topic string) bool
    
    // GetTopics 获取所有主题列表
    GetTopics() []string
}