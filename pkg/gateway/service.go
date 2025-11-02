package gateway

import (
	"context"
	"crypto/md5"
	"fmt"
	"sort"
	"sync"
	"time"

	"game-layout/pkg/log"
	"game-layout/pkg/types"
)

// ServiceInstance 服务实例信息
type ServiceInstance struct {
	ServiceName string // 服务名称
	Address     string // 服务地址
	Weight      int
	LastUpdate  time.Time
}

// ConsistentHashRing 一致性哈希环
type ConsistentHashRing struct {
	mu              sync.RWMutex
	virtualNodes    map[uint32]string   // hash -> address
	realNodes       map[string]struct{} // address -> struct
	virtualReplicas int
}

// NewConsistentHashRing 创建新的一致性哈希环
func NewConsistentHashRing(virtualReplicas int) *ConsistentHashRing {
	return &ConsistentHashRing{
		virtualNodes:    make(map[uint32]string),
		realNodes:       make(map[string]struct{}),
		virtualReplicas: virtualReplicas,
	}
}

// UpdateNodes 更新节点列表
func (c *ConsistentHashRing) UpdateNodes(nodes []string) {
	c.mu.Lock()
	// 清空当前节点
	clear(c.virtualNodes)
	clear(c.realNodes)
	c.mu.Unlock()

	// 添加所有在线实例
	for _, node := range nodes {
		c.Add(node)
	}
}

// Add 添加节点
func (c *ConsistentHashRing) Add(node string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.realNodes[node]; ok {
		return // 已经存在
	}

	c.realNodes[node] = struct{}{}

	// 添加虚拟节点
	for i := 0; i < c.virtualReplicas; i++ {
		virtualKey := fmt.Sprintf("%s#%d", node, i)
		hash := c.hashKey(virtualKey)
		c.virtualNodes[hash] = node
	}
}

// Remove 移除节点
func (c *ConsistentHashRing) Remove(node string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.realNodes[node]; !exists {
		return // 不存在
	}

	delete(c.realNodes, node)

	// 移除所有虚拟节点
	for i := 0; i < c.virtualReplicas; i++ {
		virtualKey := fmt.Sprintf("%s#%d", node, i)
		hash := c.hashKey(virtualKey)
		delete(c.virtualNodes, hash)
	}
}

// Get 根据key获取节点
func (c *ConsistentHashRing) Get(key string) string {
	hash := c.hashKey(key)

	c.mu.RLock()
	var hashes = make([]uint32, 0, 200)
	for k := range c.virtualNodes {
		hashes = append(hashes, k)
	}
	if len(hashes) == 0 {
		return ""
	}
	c.mu.RUnlock()

	sort.Slice(hashes, func(i, j int) bool { return hashes[i] < hashes[j] })

	// 二分查找
	idx := sort.Search(len(hashes), func(i int) bool { return hashes[i] >= hash })
	if idx == len(hashes) {
		idx = 0 // 环状
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	log.Info().Int("hash_idx", idx).Str("key", key).Msg("consistent hash selected node")
	return c.virtualNodes[hashes[idx]]
}

// 计算哈希值
func (c *ConsistentHashRing) hashKey(key string) uint32 {
	h := md5.New()
	h.Write([]byte(key))
	hash := h.Sum(nil)
	return uint32(hash[0])<<24 | uint32(hash[1])<<16 | uint32(hash[2])<<8 | uint32(hash[3])
}

// ServiceSelector 服务选择器
type ServiceSelector struct {
	consistentHashRing *ConsistentHashRing
}

// NewServiceSelector 创建新的服务选择器
func NewServiceSelector() *ServiceSelector {
	return &ServiceSelector{
		consistentHashRing: NewConsistentHashRing(160),
	}
}

func (s *ServiceSelector) Select(ctx context.Context, servicePath, serviceMethod string, args interface{}) string {
	req, ok := args.(*types.Req)
	if !ok {
		return s.consistentHashRing.Get("1")
	}

	addr := s.consistentHashRing.Get(req.ConnID)
	log.Info().Str("srvName", servicePath).Str("method", serviceMethod).Str("key", req.ConnID).Str("addr", addr).Msg("select service instance")

	return addr
}

func (s *ServiceSelector) UpdateServer(servers map[string]string) {
	var ss = make([]string, 0, len(servers))
	for k := range servers {
		ss = append(ss, k)
	}

	s.consistentHashRing.UpdateNodes(ss)
}
