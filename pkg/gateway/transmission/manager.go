package transmission

import (
	"context"
	"fmt"
	"sync"

	"game-layout/pkg/log"
)

// Manager 协议管理器
type Manager struct {
	protocols map[string]Protocol
	handler   EventHandler
	mu        sync.RWMutex
}

// NewManager 创建协议管理器
func NewManager(handler EventHandler) *Manager {
	return &Manager{
		protocols: make(map[string]Protocol),
		handler:   handler,
	}
}

// Register 注册协议
func (pm *Manager) Register(protocol Protocol) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	name := protocol.Name()
	if _, exists := pm.protocols[name]; exists {
		return fmt.Errorf("protocol %s already registered", name)
	}

	pm.protocols[name] = protocol
	log.Info().Str("protocol", name).Msg("Protocol registered")
	return nil
}

// Unregister 注销协议
func (pm *Manager) Unregister(name string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	delete(pm.protocols, name)
	log.Info().Str("protocol", name).Msg("Protocol unregistered")
}

// Get 获取协议
func (pm *Manager) Get(name string) (Protocol, bool) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	protocol, ok := pm.protocols[name]
	return protocol, ok
}

// StartAll 启动所有协议
func (pm *Manager) StartAll(ctx context.Context) error {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	for name, protocol := range pm.protocols {
		if err := protocol.Start(ctx); err != nil {
			return fmt.Errorf("failed to start protocol %s: %w", name, err)
		}
		log.Info().Str("protocol", name).Msg("Protocol started")
	}
	return nil
}

// StopAll 停止所有协议
func (pm *Manager) StopAll(ctx context.Context) error {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	var lastErr error
	for name, protocol := range pm.protocols {
		if err := protocol.Stop(ctx); err != nil {
			log.Error().Err(err).Str("protocol", name).Msg("Failed to stop protocol")
			lastErr = err
		} else {
			log.Info().Str("protocol", name).Msg("Protocol stopped")
		}
	}
	return lastErr
}

// GetHandler 获取事件处理器
func (pm *Manager) GetHandler() EventHandler {
	return pm.handler
}

// List 列出所有协议
func (pm *Manager) List() []string {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	names := make([]string, 0, len(pm.protocols))
	for name := range pm.protocols {
		names = append(names, name)
	}
	return names
}
