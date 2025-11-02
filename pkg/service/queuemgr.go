package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/smallnest/rpcx/log"

	"game-layout/pkg/types"
)

// RequestWrapper 请求包装结构体
type RequestWrapper struct {
	ID        string          // 请求ID
	UID       string          // 用户ID
	Method    string          // 方法名
	Args      *types.Req      // 请求参数
	Reply     *types.Resp     // 响应参数
	Ctx       context.Context // 上下文
	Timestamp int64           // 时间戳
	Priority  int             // 优先级
	Done      chan error      // 完成信号
}

// PlayerQueueManager 玩家队列管理器
type PlayerQueueManager struct {
	queues       map[string]chan *RequestWrapper
	processing   map[string]bool // 标记玩家是否正在处理
	mu           sync.RWMutex
	maxQueueSize int
}

// NewPlayerQueueManager 创建队列管理器
func NewPlayerQueueManager(maxQueueSize int) *PlayerQueueManager {
	return &PlayerQueueManager{
		queues:       make(map[string]chan *RequestWrapper),
		processing:   make(map[string]bool),
		maxQueueSize: maxQueueSize,
	}
}

// Submit 提交请求到玩家队列
func (qm *PlayerQueueManager) Submit(uid string, req *RequestWrapper) error {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	// 获取或创建玩家队列
	queue, exists := qm.queues[uid]
	if !exists {
		queue = make(chan *RequestWrapper, qm.maxQueueSize)
		qm.queues[uid] = queue
		// 启动消费者
		go qm.processPlayerQueue(uid, queue)
	}

	// 检查队列是否已满
	if len(queue) >= qm.maxQueueSize {
		return fmt.Errorf("player %s queue is full", uid)
	}

	// 设置请求ID和时间戳
	if req.ID == "" {
		req.ID = generateRequestID(uid)
	}
	req.Timestamp = time.Now().UnixNano()

	// 提交到队列
	queue <- req
	return nil
}

// processPlayerQueue 处理玩家队列
func (qm *PlayerQueueManager) processPlayerQueue(uid string, queue chan *RequestWrapper) {
	defer func() {
		qm.mu.Lock()
		delete(qm.queues, uid)
		delete(qm.processing, uid)
		qm.mu.Unlock()
		close(queue)
	}()

	for req := range queue {
		// 标记为处理中
		qm.mu.Lock()
		qm.processing[uid] = true
		qm.mu.Unlock()

		// 处理请求
		err := qm.executeRequest(req)

		// 发送处理结果
		req.Done <- err

		// 标记处理完成
		qm.mu.Lock()
		qm.processing[uid] = false
		qm.mu.Unlock()
	}
}

// executeRequest 执行请求
func (qm *PlayerQueueManager) executeRequest(req *RequestWrapper) error {
	// 这里根据方法名路由到具体的业务处理
	// 实际实现会根据具体业务逻辑调整
	log.Infof("Processing request %s for player %s", req.ID, req.UID)
	return nil
}

// RemovePlayerQueue 移除玩家队列
func (qm *PlayerQueueManager) RemovePlayerQueue(uid string) {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	if queue, exists := qm.queues[uid]; exists {
		close(queue)
		delete(qm.queues, uid)
		delete(qm.processing, uid)
	}
}

// GetQueueStatus 获取队列状态
func (qm *PlayerQueueManager) GetQueueStatus(uid string) (int, bool) {
	qm.mu.RLock()
	defer qm.mu.RUnlock()

	queue, exists := qm.queues[uid]
	if !exists {
		return 0, false
	}
	return len(queue), qm.processing[uid]
}

func generateRequestID(uid string) string {
	return fmt.Sprintf("%s_%d", uid, time.Now().UnixNano())
}
