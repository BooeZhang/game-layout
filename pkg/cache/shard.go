package cache

import (
	"sync"

	lru "github.com/hashicorp/golang-lru/v2"
)

// Shard 分片
type Shard[K comparable, T DataEntity[K]] struct {
	sync.RWMutex
	lruCache *lru.Cache[K, *Entry[K, T]]
}
