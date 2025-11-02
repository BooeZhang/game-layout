package router

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"

	"github.com/spf13/cast"

	"game-layout/pkg/kvstore"
	"game-layout/pkg/log"
)

const (
	DefaultRouterPrefix = "routes"
)

// RouteInfo 路由信息 - 统一结构定义
type RouteInfo struct {
	MsgType     uint32            `json:"msg_type"`           // 消息类型
	ServiceName string            `json:"service_name"`       // 服务名称
	Method      string            `json:"method"`             // 方法名
	Version     string            `json:"version,omitempty"`  // 版本号
	Enabled     bool              `json:"enabled"`            // 是否启用
	Weight      int               `json:"weight,omitempty"`   // 预留灰度
	Metadata    map[string]string `json:"metadata,omitempty"` // 路由元数据
}

// RouteStore 路由存储，负责从 Etcd 加载与监听路由变更
type RouteStore struct {
	prefix  string
	kvStore kvstore.KV           // KV存储用于路由配置
	reader  *InMemoryRouteReader // 内存路由读取器
}

// NewRouteStore 创建新的路由存储实例
func NewRouteStore(kv kvstore.KV, prefix string) *RouteStore {
	if prefix == "" {
		prefix = DefaultRouterPrefix
	}
	return &RouteStore{
		prefix:  prefix,
		kvStore: kv,
		reader:  NewInMemoryRouteReader(),
	}
}

// Reader 提供只读接口
func (s *RouteStore) Reader() RouteReader { return s.reader }

// Load 从存储加载所有路由
func (s *RouteStore) Load() error {
	kvs, err := s.kvStore.List(s.prefix)
	if err != nil && !errors.Is(kvstore.ErrNotFound, err) {
		return fmt.Errorf("failed to list routes: %v", err)
	}
	rs := kvstore.DecodeAll[*RouteInfo](kvs)
	s.reader.Replace(rs)
	return nil
}

// StartWatch 启动路由变更监听
func (s *RouteStore) StartWatch(ctx context.Context) {
	// 创建监听器
	watcher, err := s.kvStore.WatchTree(ctx, s.prefix, func(key string, value []byte, deleted bool) {
		var route RouteInfo
		if err := json.Unmarshal(value, &route); err != nil {
			log.Error().Err(err).Str("key", key).Msg("Failed to unmarshal route for key")
			return
		}
		log.Info().Msgf("route updated: %d -> %s.%s", route.MsgType, route.ServiceName, route.Method)
		if err := s.Load(); err != nil {
			log.Error().Err(err).Msg("route change failed to load route")
		}
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to create route watcher")
		return
	}
	defer watcher.Stop()

	// 等待上下文取消
	<-ctx.Done()
	log.Info().Msg("Route watcher context cancelled")
}

// Register 注册新路由，若已存在则返回错误
func (s *RouteStore) Register(r *RouteInfo) error {
	key := path.Join(s.prefix, cast.ToString(r.MsgType))
	ok, err := s.kvStore.Exists(key)
	if err != nil {
		return err
	}
	if ok {
		return fmt.Errorf("route already exists: %d -> %s", r.MsgType, r.Method)
	}

	return s.kvStore.PutObject(key, r)
}

// Deregister 注销路由
func (s *RouteStore) Deregister(msgType uint32) error {
	return s.kvStore.Delete(path.Join(s.prefix, cast.ToString(msgType)))
}

// BulkRegister 批量注册路由
func (s *RouteStore) BulkRegister(rs []*RouteInfo) error {
	for _, r := range rs {
		if err := s.Register(r); err != nil {
			log.Error().Err(err).Str("method", r.Method).Uint32("msgType", r.MsgType).Msg("Failed to register route")
			continue
		}
	}

	return nil
}

// GetServiceList 获取所有服务名称列表
func (s *RouteStore) GetServiceList() []string {
	return s.reader.ServiceSnapshot()
}
