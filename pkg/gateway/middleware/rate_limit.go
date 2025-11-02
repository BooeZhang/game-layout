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

// RateLimitConfig 限流配置
type RateLimitConfig struct {
	Enabled           bool          `json:"enabled"`
	RequestsPerSecond int           `json:"requests_per_second"` // 每秒请求数
	BurstSize         int           `json:"burst_size"`          // 突发请求数
	WindowSize        time.Duration `json:"window_size"`         // 时间窗口大小
}

// RateLimitMiddleware 限流中间件
type RateLimitMiddleware struct {
	config     *RateLimitConfig
	buckets    map[string]*TokenBucket // connection id -> token bucket
	mu         sync.RWMutex
	cleanupTic *time.Ticker
	stopCh     chan struct{}
}

// TokenBucket 令牌桶
type TokenBucket struct {
	capacity   int       // 桶容量
	tokens     int       // 当前令牌数
	refillRate int       // 补充速率(每秒)
	lastRefill time.Time // 上次补充时间
	mu         sync.Mutex
}

// NewRateLimitMiddleware 创建限流中间件
func NewRateLimitMiddleware(config *RateLimitConfig) *RateLimitMiddleware {
	if config == nil {
		config = &RateLimitConfig{
			Enabled:           true,
			RequestsPerSecond: 100, // 每秒100个请求
			BurstSize:         200, // 允许突发200个
			WindowSize:        time.Second,
		}
	}

	middleware := &RateLimitMiddleware{
		config:  config,
		buckets: make(map[string]*TokenBucket),
		stopCh:  make(chan struct{}),
	}

	// 启动清理协程
	middleware.startCleanup()

	return middleware
}

// ProcessMessage 处理消息限流
func (m *RateLimitMiddleware) ProcessMessage(ctx context.Context, conn *connection.Connection, message *codec.Message) (*codec.Message, error) {
	if !m.config.Enabled {
		return message, nil
	}

	// 获取连接的令牌桶
	bucket := m.getBucket(conn.ID())

	// 尝试获取令牌
	if !bucket.TryConsume() {
		log.Warn().
			Str("conn_id", conn.ID()).
			Uint32("msg_type", message.Header.Type).
			Msg("rate limit exceeded")

		return nil, errors.New("rate limit exceeded")
	}

	return message, nil
}

// getBucket 获取连接的令牌桶
func (m *RateLimitMiddleware) getBucket(connID string) *TokenBucket {
	m.mu.RLock()
	bucket, exists := m.buckets[connID]
	m.mu.RUnlock()

	if exists {
		return bucket
	}

	// 创建新的令牌桶
	m.mu.Lock()
	// 双重检查
	if bucket, exists = m.buckets[connID]; exists {
		m.mu.Unlock()
		return bucket
	}

	bucket = &TokenBucket{
		capacity:   m.config.BurstSize,
		tokens:     m.config.BurstSize,
		refillRate: m.config.RequestsPerSecond,
		lastRefill: time.Now(),
	}
	m.buckets[connID] = bucket
	m.mu.Unlock()

	return bucket
}

// TryConsume 尝试消费一个令牌
func (b *TokenBucket) TryConsume() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.refill()

	if b.tokens > 0 {
		b.tokens--
		return true
	}

	return false
}

// refill 补充令牌
func (b *TokenBucket) refill() {
	now := time.Now()
	elapsed := now.Sub(b.lastRefill)

	if elapsed < time.Second {
		return
	}

	// 计算应该补充的令牌数
	tokensToAdd := int(elapsed.Seconds()) * b.refillRate
	b.tokens = min(b.capacity, b.tokens+tokensToAdd)
	b.lastRefill = now
}

// RemoveConnection 移除连接的限流器
func (m *RateLimitMiddleware) RemoveConnection(connID string) {
	m.mu.Lock()
	delete(m.buckets, connID)
	m.mu.Unlock()
}

// startCleanup 启动清理协程
func (m *RateLimitMiddleware) startCleanup() {
	m.cleanupTic = time.NewTicker(time.Minute * 5) // 每5分钟清理一次

	go func() {
		for {
			select {
			case <-m.cleanupTic.C:
				m.cleanup()
			case <-m.stopCh:
				return
			}
		}
	}()
}

// cleanup 清理过期的令牌桶
func (m *RateLimitMiddleware) cleanup() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	for connID, bucket := range m.buckets {
		bucket.mu.Lock()
		// 如果令牌桶超过10分钟没有活动，则删除
		if now.Sub(bucket.lastRefill) > time.Minute*10 {
			delete(m.buckets, connID)
		}
		bucket.mu.Unlock()
	}
}

// Stop 停止限流中间件
func (m *RateLimitMiddleware) Stop() {
	if m.cleanupTic != nil {
		m.cleanupTic.Stop()
	}
	close(m.stopCh)
}

// GetStats 获取限流统计
func (m *RateLimitMiddleware) GetStats() map[string]interface{} {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return map[string]interface{}{
		"total_buckets": len(m.buckets),
		"enabled":       m.config.Enabled,
		"rate_limit":    m.config.RequestsPerSecond,
		"burst_size":    m.config.BurstSize,
	}
}
