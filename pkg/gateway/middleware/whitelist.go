package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"game-layout/pkg/gateway/codec"
	"game-layout/pkg/gateway/session"
	"game-layout/pkg/kvstore"
	"game-layout/pkg/log"
)

const (
	whitelistPrefix = "/gateway/whitelist/"
)

var ErrNotInWhitelist = errors.New("connection not in whitelist")

// WhitelistEntry 白名单条目
type WhitelistEntry struct {
	Key     string `json:"key"`     // IP或用户ID
	Enabled bool   `json:"enabled"` // 是否启用
	Remark  string `json:"remark"`  // 备注
	Type    string `json:"type"`    // 类型: ip, uid
}

// WhitelistMiddleware 白名单中间件
type WhitelistMiddleware struct {
	store   kvstore.KV // KV存储
	ipList  sync.Map   // IP白名单
	uidList sync.Map   // 用户ID白名单
	enabled bool       // 是否启用白名单
	mu      sync.RWMutex
	ctx     context.Context
	cancel  context.CancelFunc
}

// NewWhitelistMiddleware 创建白名单中间件
func NewWhitelistMiddleware(store kvstore.KV) *WhitelistMiddleware {
	ctx, cancel := context.WithCancel(context.Background())
	return &WhitelistMiddleware{
		store:   store,
		enabled: true,
		ctx:     ctx,
		cancel:  cancel,
	}
}

// Start 启动白名单中间件
func (m *WhitelistMiddleware) Start() error {
	log.Info().Msg("starting whitelist middleware...")

	// 初始加载白名单
	if err := m.load(); err != nil {
		log.Error().Err(err).Msg("failed to load whitelist")
		return err
	}

	// 启动监听
	go m.watch()

	log.Info().Msg("whitelist middleware started")
	return nil
}

// Stop 停止白名单中间件
func (m *WhitelistMiddleware) Stop() error {
	log.Info().Msg("stopping whitelist middleware...")
	if m.cancel != nil {
		m.cancel()
	}
	log.Info().Msg("whitelist middleware stopped")
	return nil
}

// ProcessMessage 处理消息
func (m *WhitelistMiddleware) ProcessMessage(ctx context.Context, conn *session.Session, message *codec.Packet) (*codec.Packet, error) {
	// 如果未启用白名单，直接放行
	if !m.enabled {
		return message, nil
	}
	// 检查IP白名单
	clientIP := conn.GetConnection().RemoteAddr()
	if m.isIPAllowed(conn.GetConnection().RemoteAddr()) || m.isUIDAllowed(conn.UID) {
		log.Warn().Str("ip", clientIP).Str("uid", conn.UID).Msg("IP or UID not in whitelist")
		return nil, ErrNotInWhitelist
	}

	return message, nil
}

// 检查IP是否在白名单中
func (m *WhitelistMiddleware) isIPAllowed(ip string) bool {
	_, exists := m.ipList.Load(ip)
	return !exists
}

// 检查用户ID是否在白名单中
func (m *WhitelistMiddleware) isUIDAllowed(uid string) bool {
	_, exists := m.uidList.Load(uid)
	return !exists
}

// 加载白名单
func (m *WhitelistMiddleware) load() error {
	pairs, err := m.store.List(whitelistPrefix)
	if err != nil && !errors.Is(kvstore.ErrNotFound, err) {
		return fmt.Errorf("failed to list routes: %v", err)
	}

	// 清空现有列表
	m.ipList.Range(func(key, value any) bool {
		m.ipList.Delete(key)
		return true
	})
	m.uidList.Range(func(key, value any) bool {
		m.uidList.Delete(key)
		return true
	})

	whitelist := kvstore.DecodeAll[*WhitelistEntry](pairs)
	for _, entry := range whitelist {
		if !entry.Enabled {
			continue
		}

		switch entry.Type {
		case "ip":
			m.ipList.Store(entry.Key, struct{}{})
		case "uid":
			m.uidList.Store(entry.Key, struct{}{})
		default:
			// 默认为IP
			m.ipList.Store(entry.Key, struct{}{})
		}
	}

	return nil
}

// watch 监听白名单变更
func (m *WhitelistMiddleware) watch() {
	// 创建监听器
	watcher, err := m.store.WatchTree(m.ctx, whitelistPrefix, func(key string, value []byte, deleted bool) {
		var info WhitelistEntry
		if err := json.Unmarshal(value, &info); err != nil {
			log.Error().Err(err).Str("key", key).Msg("Failed to unmarshal route for key")
			return
		}
		log.Info().Msgf("route updated: %s -> %s.%s", info.Type, info.Key, info.Remark)
		if deleted {
			m.remove(&info)
			return
		}

		// 添加或更新条目
		if info.Enabled {
			m.add(&info)
		} else {
			m.remove(&info)
		}
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to create route watcher")
		return
	}
	defer watcher.Stop()

	// 等待上下文取消
	<-m.ctx.Done()
	log.Info().Msg("Route watcher context cancelled")
}

// 添加白名单条目
func (m *WhitelistMiddleware) add(info *WhitelistEntry) {
	if info.Enabled {
		switch info.Type {
		case "ip":
			m.ipList.Store(info.Key, struct{}{})
		case "uid":
			m.uidList.Store(info.Key, struct{}{})
		default:
			m.ipList.Store(info.Key, struct{}{})
		}
	}
}

// 删除白名单条目
func (m *WhitelistMiddleware) remove(info *WhitelistEntry) {
	switch info.Type {
	case "ip":
		m.ipList.Delete(info.Key)
	case "uid":
		m.uidList.Delete(info.Key)
	default:
		m.ipList.Delete(info.Key)
	}
}
