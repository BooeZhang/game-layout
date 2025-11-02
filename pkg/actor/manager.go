package actor

import (
	"context"
	"errors"
	"sync"

	"game-layout/pkg/log"
)

var (
	ErrActorExists   = errors.New("actor already exists")
	ErrActorNotFound = errors.New("actor not found")
)

// Manager 管理多个Actor实例
type Manager[T any] struct {
	actors         sync.Map // map[string]*Ref[T]
	rootCtx        context.Context
	cancel         context.CancelFunc
	defaultOnPanic func(id string, rec any, stack []byte)
}

// NewManager 创建一个Actor管理器实例
func NewManager[T any]() *Manager[T] {
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager[T]{
		rootCtx: ctx,
		cancel:  cancel,
		defaultOnPanic: func(id string, rec any, stack []byte) {
			log.Error().Str("actor_id", id).Msgf("panic: %v\n%s", rec, stack)
		},
	}
}

// 设置全局默认 panic 回调
func (m *Manager[T]) SetDefaultOnPanic(fn func(string, any, []byte)) {
	m.defaultOnPanic = fn
}

// SpawnTyped 创建并注册一个新的 Actor
func (m *Manager[T]) SpawnTyped(id string, init T, mailboxSize int, onPanic func(string, any, []byte)) (*Ref[T], error) {
	_, loaded := m.actors.Load(id)
	if loaded {
		return nil, ErrActorExists
	}
	if onPanic == nil {
		onPanic = m.defaultOnPanic
	} else {
		userFn := onPanic
		onPanic = func(i string, r any, stack []byte) {
			userFn(i, r, stack)
			if m.defaultOnPanic != nil {
				m.defaultOnPanic(i, r, stack)
			}
		}
	}
	ref := SpawnTyped[T](m.rootCtx, id, init, mailboxSize, onPanic)
	m.actors.Store(id, ref)
	return ref, nil
}

// GetTyped 获取并做类型断言
func (m *Manager[T]) GetTyped(id string) (*Ref[T], bool) {
	v, ok := m.actors.Load(id)
	if !ok {
		return nil, false
	}
	ref, ok := v.(*Ref[T])
	return ref, ok
}

// Stop 停止单个 Actor
func (m *Manager[T]) Stop(id string) error {
	v, ok := m.actors.Load(id)
	if !ok {
		return ErrActorNotFound
	}
	switch r := v.(type) {
	case interface {
		Stop()
		Wait()
	}:
		r.Stop()
		r.Wait()
	}
	m.actors.Delete(id)
	return nil
}

// StopAll 停止所有 Actor（不关闭 Manager 自身 rootCtx）
func (m *Manager[T]) StopAll() {
	actorsCopy := make([]any, 0, 10)
	m.actors.Range(func(key, value any) bool {
		actorsCopy = append(actorsCopy, value)
		return true
	})

	for _, v := range actorsCopy {
		if r, ok := v.(interface {
			Stop()
			Wait()
		}); ok {
			r.Stop()
		}
	}

	for _, v := range actorsCopy {
		if r, ok := v.(interface{ Wait() }); ok {
			r.Wait()
		}
	}

	m.actors.Clear()
}

// Shutdown 停止所有 Actor 并取消根上下文
func (m *Manager[T]) Shutdown() {
	m.StopAll()
	m.cancel()
}

// ListIDs 返回所有已注册 Actor 的 ID
func (m *Manager[T]) ListIDs() []string {
	ids := make([]string, 0, 10)
	m.actors.Range(func(key, value any) bool {
		ids = append(ids, key.(string))
		return true
	})
	return ids
}
