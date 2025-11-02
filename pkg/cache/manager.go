package cache

import (
	"context"
	"fmt"
	"hash/fnv"
	"sync"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"

	"game-layout/pkg/log"
)

// DefaultHashFunc 默认哈希函数
func DefaultHashFunc[K comparable](key K) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(fmt.Sprintf("%v", key)))

	return h.Sum32()
}

// Manager 内存管理器
type Manager[K comparable, T DataEntity[K]] struct {
	shards             []*Shard[K, T]             // 数据分片
	shardCount         int                        // 分片数量
	shardMask          int                        // 分片掩码，用于位运算
	persistence        Persistence[K, T]          // 持久化接口
	saveChan           chan *Entry[K, T]          // 保存通道
	listeners          []DataChangeListener[K, T] // 数据变更监听器列表
	hashFunc           HashFunc[K]                // 哈希函数
	ShardCapacity      int                        // 每个分片的容量限制
	SaveBatchSize      int                        // 每次批量保存的数量
	SaveInterval       time.Duration              // 保存间隔
	EnableChangeListen bool                       // 是否启用数据变更监听
}

// NewManager 创建新的内存管理器
func NewManager[K comparable, T DataEntity[K]](persistence Persistence[K, T]) *Manager[K, T] {
	shardCount := 32
	gm := &Manager[K, T]{
		shards:        make([]*Shard[K, T], shardCount),
		shardCount:    shardCount,
		shardMask:     shardCount - 1,
		persistence:   persistence,
		saveChan:      make(chan *Entry[K, T], 10000),
		listeners:     make([]DataChangeListener[K, T], 0),
		hashFunc:      DefaultHashFunc[K],
		ShardCapacity: 1000,
		SaveBatchSize: 100,
		SaveInterval:  30 * time.Second,
	}

	// 初始化分片
	for i := 0; i < gm.shardCount; i++ {
		c, err := lru.NewWithEvict[K, *Entry[K, T]](gm.ShardCapacity, func(key K, entry *Entry[K, T]) {
			// 如果数据是脏数据，将其推入保存通道
			if entry.IsDirty() {
				select {
				case gm.saveChan <- entry:
				case <-time.After(100 * time.Millisecond): // 等待100ms
					log.Warn().Any("key", key).Msg("saveChan is full during eviction for key")
				}
			}
		})
		if err != nil {
			panic(fmt.Sprintf("failed to create lru cache for shard: %v", err))
		}
		gm.shards[i] = &Shard[K, T]{
			lruCache: c,
		}
	}

	go gm.batchSaveWorker()

	return gm
}

// 计算分片索引
func (gm *Manager[K, T]) getShardIndex(id K) int {
	hash := gm.hashFunc(id)
	return int(hash) & gm.shardMask
}

// 获取分片
func (gm *Manager[K, T]) getShard(id K) *Shard[K, T] {
	return gm.shards[gm.getShardIndex(id)]
}

// Load 加载数据到内存
func (gm *Manager[K, T]) Load(ctx context.Context, id K) (T, error) {
	var zero T
	shard := gm.getShard(id)

	shard.RLock()
	entity, exists := shard.lruCache.Get(id)
	shard.RUnlock()
	if exists {
		return entity.Value, nil
	}

	// 从持久化层加载
	value, err := gm.persistence.LoadFromDB(ctx, id)
	if err != nil {
		return zero, err
	}

	entity = NewEntry(value)
	// 存入内存
	shard.Lock()
	defer shard.Unlock()

	// Add 会处理淘汰逻辑
	shard.lruCache.Add(id, entity)

	gm.notifyCreate(entity.Value)

	return entity.Value, nil
}

// Get 获取数据（只读）
func (gm *Manager[K, T]) Get(key K) (T, error) {
	var zero T
	shard := gm.getShard(key)

	shard.RLock()
	defer shard.RUnlock()

	entity, exists := shard.lruCache.Get(key)
	if !exists {
		return zero, fmt.Errorf("entity %v not found in memory", key)
	}

	return entity.Value, nil
}

// Create 创建数据
func (gm *Manager[K, T]) Create(entity T) error {
	key := entity.GetKey()
	shard := gm.getShard(key)

	shard.Lock()
	defer shard.Unlock()

	if shard.lruCache.Contains(key) {
		return fmt.Errorf("entity %v already exists", key)
	}

	entry := NewEntry(entity)
	entity.SetVersion(1)
	entry.MarkDirtyPath("*", struct{}{}) // 标记为脏数据

	// 添加新元素
	shard.lruCache.Add(key, entry)

	// 异步保存
	select {
	case gm.saveChan <- entry:
	case <-time.After(100 * time.Millisecond):
		log.Warn().Any("key", key).Msg("saveChan is full on create, data might be lost")
	}

	gm.notifyCreate(entry.Value)

	return nil
}

// Update 更新数据
func (gm *Manager[K, T]) Update(key K, updateFunc func(entity T, dirtyPath DirtyPath) error) error {
	shard := gm.getShard(key)

	shard.Lock()
	defer shard.Unlock()

	// Peek 不会更新元素的最近使用状态，但我们需要更新，所以用 Get
	entity, exists := shard.lruCache.Get(key)
	if !exists {
		return fmt.Errorf("entity %v not found", key)
	}

	// 创建副本进行修改
	oldEntity := entity.Value.Clone().(T)

	err := updateFunc(entity.Value, entity)
	if err != nil {
		return err
	}

	if entity.IsDirty() {
		// 异步保存
		select {
		case gm.saveChan <- entity:
		case <-time.After(100 * time.Millisecond):
			log.Warn().Any("key", key).Msg("saveChan is full on update")
		}

		gm.notifyUpdate(oldEntity, entity.Value)
	}

	return nil
}

// BatchUpdate 批量更新
func (gm *Manager[K, T]) BatchUpdate(updates map[K]func(T) (bool, error)) error {
	shardUpdates := make(map[int][]struct {
		key        K
		updateFunc func(T) (bool, error)
	})

	for key, updateFunc := range updates {
		shardIndex := gm.getShardIndex(key)
		shardUpdates[shardIndex] = append(shardUpdates[shardIndex], struct {
			key        K
			updateFunc func(T) (bool, error)
		}{key, updateFunc})
	}

	var wg sync.WaitGroup
	var firstError error
	var errorMutex sync.Mutex

	for shardIndex, updates := range shardUpdates {
		wg.Add(1)
		go func(shardIndex int, updates []struct {
			key        K
			updateFunc func(T) (bool, error)
		},
		) {
			defer wg.Done()

			shard := gm.shards[shardIndex]
			shard.Lock()
			defer shard.Unlock()

			for _, update := range updates {
				entity, exists := shard.lruCache.Get(update.key)
				if !exists {
					continue
				}

				oldEntity := entity.Value.Clone().(T)

				modified, err := update.updateFunc(entity.Value)
				if err != nil {
					errorMutex.Lock()
					if firstError == nil {
						firstError = err
					}
					errorMutex.Unlock()
					continue
				}

				if modified && entity.IsDirty() {
					select {
					case gm.saveChan <- entity:
					case <-time.After(100 * time.Millisecond):
						log.Warn().Any("key", update.key).Msg("saveChan is full on create, data might be lost")
					}
					gm.notifyUpdate(oldEntity, entity.Value)
				}
			}
		}(shardIndex, updates)
	}

	wg.Wait()
	return firstError
}

// Delete 删除数据
func (gm *Manager[K, T]) Delete(key K) error {
	shard := gm.getShard(key)

	shard.Lock()
	defer shard.Unlock()

	entity, exists := shard.lruCache.Get(key)
	if !exists {
		return fmt.Errorf("entity %v not found in memory", key)
	}

	shard.lruCache.Remove(key)
	gm.notifyDelete(entity.Value)

	return nil
}

// 批量保存工作协程
func (gm *Manager[K, T]) batchSaveWorker() {
	batch := make([]*DirtyData[T], 0, gm.SaveBatchSize)
	ticker := time.NewTicker(gm.SaveInterval)
	defer ticker.Stop()

	for {
		select {
		case entity, ok := <-gm.saveChan:
			if !ok {
				// 通道关闭，刷新剩余的批次并退出协程
				if len(batch) > 0 {
					gm.flushBatch(batch)
				}
				return
			}

			batch = append(batch, entityToDirtyData(entity))
			if len(batch) >= gm.SaveBatchSize {
				// 批次已满，立即刷新
				gm.flushBatch(batch)
				batch = make([]*DirtyData[T], 0, gm.SaveBatchSize) // 重置切片
				ticker.Reset(gm.SaveInterval)                      // 刷新后重置计时器
			}
		case <-ticker.C:
			if len(batch) > 0 {
				gm.flushBatch(batch)
				batch = make([]*DirtyData[T], 0, gm.SaveBatchSize) // 重置切片
			}
		}
	}
}

// 刷新批量数据
func (gm *Manager[K, T]) flushBatch(entities []*DirtyData[T]) {
	mergedMap := make(map[K]*DirtyData[T])
	for _, e := range entities {
		if e == nil {
			continue
		}

		key := e.Entity.GetKey()
		if exist, ok := mergedMap[key]; ok {
			// 如果任一包含 "*" 直接升级为全量
			_, full1 := exist.DirtyPaths["*"]
			_, full2 := e.DirtyPaths["*"]
			if full1 || full2 {
				exist.DirtyPaths = map[string]any{"*": struct{}{}}
				// 取最新版本（假设版本已在上层更新逻辑中递增）
				if e.Entity.GetVersion() > exist.Entity.GetVersion() {
					exist.Entity.SetVersion(e.Entity.GetVersion())
				}
				continue
			}

			// 合并局部字段（后写覆盖先写）
			for path, v := range e.DirtyPaths {
				exist.DirtyPaths[path] = v
			}
			if e.Entity.GetVersion() > exist.Entity.GetVersion() {
				exist.Entity.SetVersion(e.Entity.GetVersion())
			}
		} else {
			// 深拷贝 DirtyPaths（避免后续清理时影响原结构）
			cp := make(map[string]any, len(e.DirtyPaths))
			for k, v := range e.DirtyPaths {
				cp[k] = v
			}
			mergedMap[key] = &DirtyData[T]{
				Entity:     e.Entity,
				DirtyPaths: cp,
			}
		}
	}

	if len(mergedMap) == 0 {
		return
	}

	mergedSlice := make([]*DirtyData[T], 0, len(mergedMap))
	for _, v := range mergedMap {
		mergedSlice = append(mergedSlice, v)
	}

	if err := gm.persistence.FlushDirtyToDB(mergedSlice); err != nil {
		return
	}

	// 批量清除脏标记
	for _, entity := range mergedSlice {
		shard := gm.getShard(entity.Entity.GetKey())
		shard.Lock()
		if e, ok := shard.lruCache.Peek(entity.Entity.GetKey()); ok {
			e.ClearDirtyPaths()
		}
		shard.Unlock()
	}
}

// AddListener 添加数据变更监听器
func (gm *Manager[K, T]) AddListener(listener DataChangeListener[K, T]) {
	gm.listeners = append(gm.listeners, listener)
}

// 触发创建事件
func (gm *Manager[K, T]) notifyCreate(entity T) {
	if !gm.EnableChangeListen {
		return
	}
	for _, listener := range gm.listeners {
		listener.OnCreate(entity)
	}
}

// 触发更新事件
func (gm *Manager[K, T]) notifyUpdate(oldEntity, newEntity T) {
	if !gm.EnableChangeListen {
		return
	}
	for _, listener := range gm.listeners {
		listener.OnUpdate(oldEntity, newEntity)
	}
}

// 触发删除事件
func (gm *Manager[K, T]) notifyDelete(entity T) {
	if !gm.EnableChangeListen {
		return
	}
	for _, listener := range gm.listeners {
		listener.OnDelete(entity)
	}
}

// 将 Entry 转换为 DirtyData DTO
func entityToDirtyData[K comparable, T DataEntity[K]](entity *Entry[K, T]) *DirtyData[T] {
	return &DirtyData[T]{
		Entity:     entity.Value,
		DirtyPaths: entity.GetDirtyPaths(),
	}
}
