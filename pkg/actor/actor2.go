package actor

import (
	"context"
	"errors"
	"runtime/debug"
	"sync"
)

var (
	ErrStopped     = errors.New("actor stopped")
	ErrMailboxFull = errors.New("mailbox full")
)

// Handler 定义处理函数类型
type Handler[T any] func(*T, any) any

// 封装消息和回复通道
type envelope[T any] struct {
	msg   any
	reply chan any
}

// Ref Actor引用
type Ref[T any] struct {
	id      string
	state   *T
	mailbox chan envelope[T]
	ctx     context.Context
	cancel  context.CancelFunc

	wg       sync.WaitGroup
	onPanic  func(id string, rec any, stack []byte)
	capacity int
}

// SpawnTyped 创建一个类型化的Actor
func SpawnTyped[T any](parent context.Context, id string, init T, mailboxSize int, onPanic func(string, any, []byte)) *Ref[T] {
	if mailboxSize <= 0 {
		mailboxSize = 1024
	}
	ctx, cancel := context.WithCancel(parent)
	r := &Ref[T]{
		id:       id,
		state:    &init,
		mailbox:  make(chan envelope[T], mailboxSize),
		ctx:      ctx,
		cancel:   cancel,
		onPanic:  onPanic,
		capacity: mailboxSize,
	}
	r.wg.Add(1)
	go r.loop()
	return r
}

// Actor消息处理循环
func (r *Ref[T]) loop() {
	defer r.wg.Done()
	for {
		select {
		case env := <-r.mailbox:
			r.handle(env)
		case <-r.ctx.Done():
			// drain
			for {
				select {
				case env := <-r.mailbox:
					r.handle(env)
				default:
					return
				}
			}
		}
	}
}

// 处理单条消息，包含异常恢复
func (r *Ref[T]) handle(env envelope[T]) {
	var resp any
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				if r.onPanic != nil {
					r.onPanic(r.id, rec, debug.Stack())
				}
				resp = nil
			}
		}()
		switch m := env.msg.(type) {
		case func(*T):
			m(r.state)
			resp = nil
		case func(*T) any:
			resp = m(r.state)
		default:
			// unknown message type
		}
	}()
	if env.reply != nil {
		select {
		case env.reply <- resp:
		default:
		}
	}
}

// Tell 发送单向消息
func (r *Ref[T]) Tell(fn func(*T)) error {
	// 快速状态检查，避免阻塞
	select {
	case <-r.ctx.Done():
		return ErrStopped
	default:
	}

	// 尝试发送消息
	select {
	case r.mailbox <- envelope[T]{msg: fn}:
		return nil
	default:
		// 可选：阻塞或丢弃策略
		return ErrMailboxFull
	}
}

// Ask 发送请求消息并等待回复
func (r *Ref[T]) Ask(ctx context.Context, fn func(*T) any) (any, error) {
	select {
	case <-r.ctx.Done():
		return nil, ErrStopped
	default:
	}
	reply := make(chan any, 1)
	select {
	case r.mailbox <- envelope[T]{msg: fn, reply: reply}:
	default:
		return nil, ErrMailboxFull
	}
	select {
	case res := <-reply:
		return res, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Stop 停止Actor
func (r *Ref[T]) Stop() { r.cancel() }

// Wait 等待Actor完全停止
func (r *Ref[T]) Wait() { r.wg.Wait() }

// ID 返回Actor的唯一标识
func (r *Ref[T]) ID() string { return r.id }
