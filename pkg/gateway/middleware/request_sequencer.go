package middleware

import (
	"context"
	"errors"
	"sync"
	"time"

	"game-layout/pkg/log"
	"game-layout/pkg/network/codec"
	"game-layout/pkg/network/connection"
)

var (
	ErrMessageDropped = errors.New("message dropped due to queue full")
	ErrSessionBusy    = errors.New("session is busy processing")
)

// SequencerConfig 序列化配置
type SequencerConfig struct {
	Enabled        bool          // 是否启用
	QueueSize      int           // 每个会话的消息队列大小
	MaxWaitTime    time.Duration // 最大等待时间
	DropOnFull     bool          // 队列满时是否丢弃消息
	ParallelTypes  []uint32      // 允许并行处理的消息类型（如心跳）
	EnablePriority bool          // 是否启用优先级队列
}

// MessageSequencer 消息序列化中间件
type MessageSequencer struct {
	config *SequencerConfig
	// 每个会话的消息队列
	sessions sync.Map // map[string]*sessionQueue
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

// sessionQueue 会话消息队列
type sessionQueue struct {
	sessionID  string
	queue      chan *queuedMessage
	processing int32 // 0=空闲, 1=处理中
	lastActive time.Time
	mu         sync.Mutex
}

// queuedMessage 队列中的消息
type queuedMessage struct {
	conn      *connection.Connection
	message   *codec.Message
	priority  int
	timestamp time.Time
	done      chan error
}

// NewMessageSequencer 创建消息序列化中间件
func NewMessageSequencer(config *SequencerConfig) *MessageSequencer {
	if config == nil {
		config = &SequencerConfig{
			Enabled:     true,
			QueueSize:   1000,
			MaxWaitTime: 10 * time.Second,
			DropOnFull:  false,
		}
	}

	if config.QueueSize <= 0 {
		config.QueueSize = 1000
	}

	if config.MaxWaitTime <= 0 {
		config.MaxWaitTime = 10 * time.Second
	}

	ctx, cancel := context.WithCancel(context.Background())

	ms := &MessageSequencer{
		config: config,
		ctx:    ctx,
		cancel: cancel,
	}

	// 启动清理协程
	ms.wg.Add(1)
	go ms.cleanupInactiveSessions()

	return ms
}

// ProcessMessage 处理消息
func (ms *MessageSequencer) ProcessMessage(ctx context.Context, conn *connection.Connection, message *codec.Message) (*codec.Message, error) {
	if !ms.config.Enabled {
		return message, nil
	}

	// 检查是否为可并行处理的消息类型
	if ms.isParallelType(message.Header.Type) {
		return message, nil
	}

	// 获取会话ID（可以是连接ID或用户ID）
	sessionID := ms.getSessionID(conn)
	if sessionID == "" {
		log.Warn().Str("conn_id", conn.ID()).Msg("failed to get session id")
		return message, nil
	}

	// 获取或创建会话队列
	queue := ms.getOrCreateQueue(sessionID)

	// 创建队列消息
	qm := &queuedMessage{
		conn:      conn,
		message:   message,
		priority:  ms.getMessagePriority(message.Header.Type),
		timestamp: time.Now(),
		done:      make(chan error, 1),
	}

	// 尝试加入队列
	select {
	case queue.queue <- qm:
		// 启动处理器（如果未运行）
		go ms.processQueue(queue)

	case <-time.After(100 * time.Millisecond):
		if ms.config.DropOnFull {
			log.Warn().
				Str("session_id", sessionID).
				Uint32("msg_type", message.Header.Type).
				Msg("message dropped: queue full")
			return nil, ErrMessageDropped
		}

		// 等待入队
		select {
		case queue.queue <- qm:
			go ms.processQueue(queue)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	// 等待处理完成
	select {
	case err := <-qm.done:
		if err != nil {
			return nil, err
		}
		return message, nil
	case <-time.After(ms.config.MaxWaitTime):
		return nil, errors.New("message processing timeout")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// processQueue 处理队列消息
func (ms *MessageSequencer) processQueue(queue *sessionQueue) {
	// 使用CAS确保只有一个协程处理队列
	queue.mu.Lock()
	if queue.processing == 1 {
		queue.mu.Unlock()
		return
	}
	queue.processing = 1
	queue.mu.Unlock()

	defer func() {
		queue.mu.Lock()
		queue.processing = 0
		queue.mu.Unlock()
	}()

	for {
		select {
		case qm := <-queue.queue:
			// 这里不实际处理消息，只是标记可以继续
			// 实际处理由后续中间件和路由器完成
			qm.done <- nil
			queue.lastActive = time.Now()

		case <-time.After(100 * time.Millisecond):
			// 队列为空，退出处理
			return
		}
	}
}

// getOrCreateQueue 获取或创建会话队列
func (ms *MessageSequencer) getOrCreateQueue(sessionID string) *sessionQueue {
	if val, ok := ms.sessions.Load(sessionID); ok {
		return val.(*sessionQueue)
	}

	queue := &sessionQueue{
		sessionID:  sessionID,
		queue:      make(chan *queuedMessage, ms.config.QueueSize),
		processing: 0,
		lastActive: time.Now(),
	}

	actual, loaded := ms.sessions.LoadOrStore(sessionID, queue)
	if loaded {
		return actual.(*sessionQueue)
	}

	return queue
}

// getSessionID 获取会话ID
func (ms *MessageSequencer) getSessionID(conn *connection.Connection) string {
	// 优先使用用户ID
	if userID, ok := conn.GetMetadata("user_id"); ok {
		if uid, ok := userID.(string); ok && uid != "" {
			return "user:" + uid
		}
	}

	// 否则使用连接ID
	return "conn:" + conn.ID()
}

// isParallelType 检查是否为可并行处理的消息类型
func (ms *MessageSequencer) isParallelType(msgType uint32) bool {
	for _, pt := range ms.config.ParallelTypes {
		if msgType == pt {
			return true
		}
	}
	return false
}

// getMessagePriority 获取消息优先级
func (ms *MessageSequencer) getMessagePriority(msgType uint32) int {
	// 可以根据消息类型返回不同优先级
	// 数字越小优先级越高
	return 0
}

// cleanupInactiveSessions 清理不活跃的会话
func (ms *MessageSequencer) cleanupInactiveSessions() {
	defer ms.wg.Done()

	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			now := time.Now()
			ms.sessions.Range(func(key, value interface{}) bool {
				queue := value.(*sessionQueue)
				if now.Sub(queue.lastActive) > 5*time.Minute {
					ms.sessions.Delete(key)
					close(queue.queue)
					log.Debug().Str("session_id", queue.sessionID).Msg("session queue cleaned up")
				}
				return true
			})

		case <-ms.ctx.Done():
			return
		}
	}
}

// Stop 停止中间件
func (ms *MessageSequencer) Stop() {
	ms.cancel()
	ms.wg.Wait()
}
