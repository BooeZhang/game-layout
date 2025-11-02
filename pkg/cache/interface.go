package cache

import (
	"context"
)

// HashFunc 哈希函数类型
type HashFunc[K comparable] func(key K) uint32

// DirtyData 是一个数据传输对象（DTO），用于将脏实体及其变更的字段
// 从缓存层传递到持久化层。
type DirtyData[T any] struct {
	Entity     T              // 数据实体本身
	DirtyPaths map[string]any // 变更的字段路径和新值
}

// DataEntity 数据实体接口 - 所有可存储的数据类型必须实现此接口
type DataEntity[K comparable] interface {
	GetKey() K            // 获取实体的唯一键
	GetVersion() int64    // 获取版本号
	SetVersion(v int64)   // 设置版本号
	Clone() DataEntity[K] // 深度拷贝
}

// Persistence 持久化接口
type Persistence[K comparable, T DataEntity[K]] interface {
	LoadFromDB(ctx context.Context, id K) (T, error)
	FlushDirtyToDB(entities []*DirtyData[T]) error
}

// DataChangeListener 数据变更监听器
type DataChangeListener[K comparable, T DataEntity[K]] interface {
	OnCreate(entity T)
	OnUpdate(oldEntity, newEntity T)
	OnDelete(entity T)
}

// DirtyPath 定义了标记脏路径的能力
type DirtyPath interface {
	MarkDirtyPath(path string, value any)
}

// versionedEntity 是一个内部接口，用于 BaseEntity 回调更新版本号
type versionedEntity[K comparable] interface {
	getForVersion() DataEntity[K]
}
