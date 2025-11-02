package cache

import (
	"sync"
	"sync/atomic"
)

// Entry 是缓存中存储的实际条目，它包装了用户数据和缓存元数据。
type Entry[K comparable, T DataEntity[K]] struct {
	Value          T // 用户数据实体
	*BaseEntity[K]   // 嵌入 BaseEntity 以支持脏数据跟踪
}

// NewEntry 创建一个新的缓存条目
func NewEntry[K comparable, T DataEntity[K]](value T) *Entry[K, T] {
	entry := &Entry[K, T]{
		Value: value,
	}
	entry.BaseEntity = newBaseEntity[K](entry) // 传入 entry 自身
	return entry
}

// getForVersion 实现 versionedEntity 接口
func (e *Entry[K, T]) getForVersion() DataEntity[K] {
	return e.Value
}

// BaseEntity 提供了 DataEntity 接口的基本实现，支持嵌套脏标记
type BaseEntity[K comparable] struct {
	dirty      atomic.Bool        // 脏数据标记
	mu         sync.RWMutex       // 保护脏路径映射的读写锁
	dirtyPaths map[string]any     // 脏数据路径及其值
	owner      versionedEntity[K] // 指向拥有此 BaseEntity 的实体（Entry）
}

// newBaseEntity 创建一个新的 BaseEntity
func newBaseEntity[K comparable](owner versionedEntity[K]) *BaseEntity[K] {
	return &BaseEntity[K]{
		dirtyPaths: make(map[string]any),
		owner:      owner,
	}
}

// IsDirty 检查实体是否为脏
func (be *BaseEntity[K]) IsDirty() bool {
	return be.dirty.Load()
}

// MarkDirtyPath 标记某个字段路径为脏，并记录其当前值。
// 用于后续的数据库增量更新。
func (be *BaseEntity[K]) MarkDirtyPath(path string, value any) {
	if !be.IsDirty() {
		be.dirty.Store(true)
		if be.owner != nil {
			entity := be.owner.getForVersion()
			entity.SetVersion(entity.GetVersion() + 1)
		}
	}

	be.mu.Lock()
	defer be.mu.Unlock()
	if be.dirtyPaths == nil {
		be.dirtyPaths = make(map[string]any)
	}

	be.dirtyPaths[path] = value
}

// GetDirtyPaths 获取所有脏字段的路径和值
func (be *BaseEntity[K]) GetDirtyPaths() map[string]any {
	be.mu.RLock()
	defer be.mu.RUnlock()
	// 返回副本以保证并发安全
	paths := make(map[string]any, len(be.dirtyPaths))
	for k, v := range be.dirtyPaths {
		paths[k] = v
	}
	return paths
}

// ClearDirtyPaths 清除所有脏标记和路径
func (be *BaseEntity[K]) ClearDirtyPaths() {
	be.dirty.Store(false)

	be.mu.Lock()
	defer be.mu.Unlock()
	clear(be.dirtyPaths)
}
