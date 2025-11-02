package messagebus

import (
	"fmt"
	"sync"
	"sync/atomic"
)

// subscription 表示一个消息订阅
type subscription struct {
    id      string
    handler Handler
}

// LocalMessageBus 提供基于内存的消息总线实现
type LocalMessageBus struct {
    subscribers sync.Map    // topic -> map[string]subscription
    idCounter   atomic.Int64
    mu          sync.RWMutex
}

// NewLocalMessageBus 创建一个新的本地消息总线
func NewLocalMessageBus() MessageBus {
    return &LocalMessageBus{}
}

// generateSubscriptionID 生成唯一的订阅ID
func (mb *LocalMessageBus) generateSubscriptionID() string {
    return fmt.Sprintf("sub_%d", mb.idCounter.Add(1))
}

// Publish 发布消息到指定主题
func (mb *LocalMessageBus) Publish(topic string, msg interface{}) error {
    if subs, ok := mb.subscribers.Load(topic); ok {
        subscribers := subs.(map[string]subscription)
        mb.mu.RLock()
        defer mb.mu.RUnlock()
        
        for _, sub := range subscribers {
            // 异步调用处理器以避免阻塞
            go sub.handler(topic, msg)
        }
    }
    return nil
}

// Subscribe 订阅主题
func (mb *LocalMessageBus) Subscribe(topic string, handler Handler) (string, error) {
    mb.mu.Lock()
    defer mb.mu.Unlock()
    
    subID := mb.generateSubscriptionID()
    sub := subscription{
        id:      subID,
        handler: handler,
    }
    
    var subscribers map[string]subscription
    if value, ok := mb.subscribers.Load(topic); ok {
        subscribers = value.(map[string]subscription)
    } else {
        subscribers = make(map[string]subscription)
    }
    
    subscribers[subID] = sub
    mb.subscribers.Store(topic, subscribers)
    
    return subID, nil
}

// Unsubscribe 取消订阅
func (mb *LocalMessageBus) Unsubscribe(topic string, subscriptionID string) error {
    mb.mu.Lock()
    defer mb.mu.Unlock()
    
    if value, ok := mb.subscribers.Load(topic); ok {
        subscribers := value.(map[string]subscription)
        delete(subscribers, subscriptionID)
        
        if len(subscribers) == 0 {
            mb.subscribers.Delete(topic)
        } else {
            mb.subscribers.Store(topic, subscribers)
        }
        return nil
    }
    
    return fmt.Errorf("topic %s not found", topic)
}

// Close 关闭消息总线
func (mb *LocalMessageBus) Close() error {
    mb.mu.Lock()
    defer mb.mu.Unlock()
    
    mb.subscribers.Range(func(key, value interface{}) bool {
        mb.subscribers.Delete(key)
        return true
    })
    
    return nil
}

// HasTopic 检查主题是否存在
func (mb *LocalMessageBus) HasTopic(topic string) bool {
    _, ok := mb.subscribers.Load(topic)
    return ok
}

// GetTopics 获取所有主题列表
func (mb *LocalMessageBus) GetTopics() []string {
    topics := make([]string, 0)
    mb.subscribers.Range(func(key, value interface{}) bool {
        topics = append(topics, key.(string))
        return true
    })
    return topics
}