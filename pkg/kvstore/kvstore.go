package kvstore

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rpcxio/libkv"
	"github.com/rpcxio/libkv/store"
	estore "github.com/rpcxio/rpcx-etcd/store"
	_ "github.com/rpcxio/rpcx-etcd/store/etcdv3"
)

// 注册支持的存储后端
func init() {
	// consul.Register()
	// redis.Register()
}

var (
	globalOnce sync.Once
	globalKV   KV
)

// InitGlobal 初始化全局 KVStore（只执行一次，多次调用返回同一个实例）
func InitGlobal(storeType StoreType, endpoints []string, options *Options) (KV, error) {
	var initErr error
	globalOnce.Do(func() {
		kv, err := New(storeType, endpoints, options)
		if err != nil {
			initErr = err
			return
		}
		globalKV = kv
	})
	if initErr != nil {
		return nil, initErr
	}
	return globalKV, nil
}

// GetGlobal 获取全局 KVStore，未初始化返回 nil
func GetGlobal() KV {
	return globalKV
}

// MustGlobal 获取全局 KVStore，未初始化 panic
func MustGlobal() KV {
	if globalKV == nil {
		panic(ErrGlobalNotInit)
	}
	return globalKV
}

var (
	ErrNotFound   = store.ErrKeyNotFound
	ErrNotSupport = fmt.Errorf("backend not supported")
	ErrInvalidArg = fmt.Errorf("invalid argument")

	ErrGlobalNotInit = fmt.Errorf("global kvstore not initialized")
)

// KV 表示存储键值对的基本接口
type KV interface {
	Put(key string, value []byte) error
	PutWithTTL(key string, value []byte, ttl time.Duration) error
	Get(key string) ([]byte, error)
	Delete(key string) error
	Exists(key string) (bool, error)

	PutObject(key string, obj any) error // 对象操作 (JSON序列化)
	PutObjectWithTTL(key string, obj any, ttl time.Duration) error
	GetObject(key string, obj any) error

	List(directory string) (map[string][]byte, error) // 目录操作

	Watch(ctx context.Context, key string, handler WatchHandler) (Watcher, error) // 监听操作
	WatchTree(ctx context.Context, directory string, handler WatchHandler) (Watcher, error)

	Close() error // 关闭清理
}

// KVPair 表示一个键值对
type KVPair struct {
	Key   string
	Value []byte
}

// WatchHandler 是监听变化的回调函数
type WatchHandler func(key string, value []byte, deleted bool)

// Watcher 表示监听器，可以停止监听
type Watcher interface {
	// Stop 停止监听
	Stop()
}

// StoreType 表示存储后端类型
type StoreType string

const (
	ETCD   StoreType = "etcd"
	CONSUL StoreType = "consul"
	REDIS  StoreType = "redis"
)

// Options 存储配置选项
type Options struct {
	ConnectionTimeout time.Duration
	Username          string
	Password          string
	TLS               any // TLS 配置，具体类型由实现决定
}

// KVStore 是基于 libkv 的 KV 存储实现
type KVStore struct {
	client   store.Store
	watchers map[string]context.CancelFunc
	mu       sync.RWMutex
}

// watcher 内部监听器实现
type watcher struct {
	cancel context.CancelFunc
}

// Stop 停止监听
func (w *watcher) Stop() {
	if w.cancel != nil {
		w.cancel()
	}
}

// New 创建一个新的KV存储实例
func New(storeType StoreType, endpoints []string, options *Options) (KV, error) {
	if len(endpoints) == 0 {
		return nil, ErrInvalidArg
	}

	if options == nil {
		options = &Options{
			ConnectionTimeout: 10 * time.Second,
		}
	}

	// 获取存储后端类型
	backend, err := getBackendType(storeType)
	if err != nil {
		return nil, err
	}

	// 创建存储配置
	config := &store.Config{
		ConnectionTimeout: options.ConnectionTimeout,
		PersistConnection: false,
		Username:          options.Username,
		Password:          options.Password,
	}

	// 创建存储客户端
	client, err := libkv.NewStore(backend, endpoints, config)
	if err != nil {
		return nil, fmt.Errorf("failed to create store: %w", err)
	}

	return &KVStore{
		client:   client,
		watchers: make(map[string]context.CancelFunc),
	}, nil
}

// Put 存储键值对
func (kv *KVStore) Put(key string, value []byte) error {
	return kv.client.Put(key, value, nil)
}

// PutWithTTL 存储带TTL的键值对
func (kv *KVStore) PutWithTTL(key string, value []byte, ttl time.Duration) error {
	return kv.client.Put(key, value, &store.WriteOptions{TTL: ttl})
}

// Get 获取值
func (kv *KVStore) Get(key string) ([]byte, error) {
	pair, err := kv.client.Get(key)
	if err != nil {
		return nil, err
	}
	return pair.Value, nil
}

// Delete 删除键
func (kv *KVStore) Delete(key string) error {
	return kv.client.Delete(key)
}

// Exists 检查键是否存在
func (kv *KVStore) Exists(key string) (bool, error) {
	return kv.client.Exists(key)
}

// PutObject 存储对象
func (kv *KVStore) PutObject(key string, obj any) error {
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return kv.Put(key, data)
}

// PutObjectWithTTL 存储带TTL的对象
func (kv *KVStore) PutObjectWithTTL(key string, obj any, ttl time.Duration) error {
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return kv.PutWithTTL(key, data, ttl)
}

// GetObject 获取对象
func (kv *KVStore) GetObject(key string, obj any) error {
	data, err := kv.Get(key)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, obj)
}

// List 列出目录中所有键值对
func (kv *KVStore) List(directory string) (map[string][]byte, error) {
	pairs, err := kv.client.List(directory)
	if err != nil {
		return nil, err
	}

	result := make(map[string][]byte, len(pairs))
	for _, pair := range pairs {
		result[pair.Key] = pair.Value
	}

	return result, nil
}

// Watch 监听单个键的变化
func (kv *KVStore) Watch(ctx context.Context, key string, handler WatchHandler) (Watcher, error) {
	if handler == nil {
		return nil, ErrInvalidArg
	}

	// 创建监听上下文
	watchCtx, cancel := context.WithCancel(ctx)

	// 记录监听器
	watcherKey := "key:" + key
	kv.mu.Lock()
	if _, exists := kv.watchers[watcherKey]; exists {
		kv.mu.Unlock()
		cancel()
		return nil, fmt.Errorf("already watching key: %s", key)
	}
	kv.watchers[watcherKey] = cancel
	kv.mu.Unlock()

	// 启动监听
	go func() {
		defer func() {
			kv.mu.Lock()
			delete(kv.watchers, watcherKey)
			kv.mu.Unlock()
		}()

		for {
			select {
			case <-watchCtx.Done():
				return
			default:
				// 使用libkv的Watch功能
				stopCh := make(chan struct{})
				go func() {
					<-watchCtx.Done()
					close(stopCh)
				}()

				eventCh, err := kv.client.Watch(key, stopCh)
				if err != nil {
					// 等待一段时间后重试
					select {
					case <-watchCtx.Done():
						return
					case <-time.After(5 * time.Second):
						continue
					}
				}

				for {
					select {
					case <-watchCtx.Done():
						return
					case pair, ok := <-eventCh:
						if !ok {
							// 监听通道关闭，重新开始监听
							goto restart
						}

						// 处理事件，这里简化处理，假设有值就是更新，没有值就是删除
						if pair != nil {
							handler(pair.Key, pair.Value, false)
						} else {
							handler(key, nil, true)
						}
					}
				}
			restart:
				// 重新开始监听
			}
		}
	}()

	return &watcher{cancel: cancel}, nil
}

// WatchTree 监听目录的变化
func (kv *KVStore) WatchTree(ctx context.Context, directory string, handler WatchHandler) (Watcher, error) {
	if handler == nil {
		return nil, ErrInvalidArg
	}

	// 确保目录格式正确
	if !strings.HasSuffix(directory, "/") {
		directory = directory + "/"
	}

	// 创建监听上下文
	watchCtx, cancel := context.WithCancel(ctx)

	// 记录监听器
	watcherKey := "tree:" + directory
	kv.mu.Lock()
	if _, exists := kv.watchers[watcherKey]; exists {
		kv.mu.Unlock()
		cancel()
		return nil, fmt.Errorf("already watching directory: %s", directory)
	}
	kv.watchers[watcherKey] = cancel
	kv.mu.Unlock()

	// 启动监听
	go func() {
		defer func() {
			kv.mu.Lock()
			delete(kv.watchers, watcherKey)
			kv.mu.Unlock()
		}()

		for {
			select {
			case <-watchCtx.Done():
				return
			default:
				// 使用libkv的WatchTree功能
				stopCh := make(chan struct{})
				go func() {
					<-watchCtx.Done()
					close(stopCh)
				}()

				eventCh, err := kv.client.WatchTree(directory, stopCh)
				if err != nil {
					// 等待一段时间后重试
					select {
					case <-watchCtx.Done():
						return
					case <-time.After(5 * time.Second):
						continue
					}
				}

				for {
					select {
					case <-watchCtx.Done():
						return
					case pairs, ok := <-eventCh:
						if !ok {
							// 监听通道关闭，重新开始监听
							goto restart
						}

						// 处理事件
						for _, pair := range pairs {
							if pair != nil {
								handler(pair.Key, pair.Value, false)
							}
						}
					}
				}
			restart:
				// 重新开始监听
			}
		}
	}()

	return &watcher{cancel: cancel}, nil
}

// Close 关闭KV存储
func (kv *KVStore) Close() error {
	// 取消所有监听
	kv.mu.Lock()
	for _, cancel := range kv.watchers {
		cancel()
	}
	kv.watchers = make(map[string]context.CancelFunc)
	kv.mu.Unlock()

	// 关闭底层存储
	return nil // libkv的Store接口没有Close方法
}

// 获取存储后端类型
func getBackendType(storeType StoreType) (store.Backend, error) {
	switch storeType {
	case ETCD:
		return estore.ETCDV3, nil
	case CONSUL:
		return store.CONSUL, nil
	case REDIS:
		return store.REDIS, nil
	default:
		return "", ErrNotSupport
	}
}

// 比较两个字节数组是否相等
func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// DecodeAll 解码所有数据
func DecodeAll[T any](kvs map[string][]byte) []T {
	out := make([]T, 0, len(kvs))
	for k, v := range kvs {
		if !strings.Contains(k, "/") {
			continue
		}
		var r T
		if json.Unmarshal(v, &r) == nil {
			out = append(out, r)
		}
	}
	return out
}
