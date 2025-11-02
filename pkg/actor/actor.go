package actor

//
// import (
// 	"context"
// 	"errors"
// 	"sync"
//
// 	"game-layout/pkg/log"
// )
//
// // message 统一的内部消息结构
// type message struct {
// 	fn     func(state any) any
// 	result chan any
// }
//
// // Result 响应的结果
// type Result struct {
// 	Data any
// 	Err  error
// }
//
// // Ref 表示一个具体的Actor引用
// type Ref struct {
// 	id       string
// 	state    any
// 	mailbox  chan message
// 	ctx      context.Context
// 	cancel   context.CancelFunc
// 	draining bool
// }
//
// // 单线程处理消息，退出时自动 drain 剩余消息
// func (r *Ref) loop() {
// 	for {
// 		select {
// 		case msg := <-r.mailbox:
// 			r.handle(msg)
// 		case <-r.ctx.Done():
// 			// drain 剩余
// 			for {
// 				select {
// 				case msg := <-r.mailbox:
// 					r.handle(msg)
// 				default:
// 					return
// 				}
// 			}
// 		}
// 	}
// }
//
// // 处理单条消息，包含异常恢复
// func (r *Ref) handle(msg message) {
// 	var res any
// 	func() {
// 		defer func() {
// 			if rec := recover(); rec != nil {
// 				log.Error().
// 					Interface("recover", rec).
// 					Str("actor_id", r.id).
// 					Msg("actor panic recovered")
// 				res = nil
// 			}
// 		}()
// 		res = msg.fn(r.state)
// 	}()
// 	if msg.result != nil {
// 		// 非阻塞（容量=1），保证不阻塞主循环
// 		msg.result <- res
// 	}
// }
//
// // Tell 单向发送
// func (r *Ref) Tell(fn func(state any)) error {
// 	select {
// 	case <-r.ctx.Done():
// 		return errors.New("actor stopped")
// 	default:
// 	}
//
// 	r.mailbox <- message{
// 		fn: func(s any) any {
// 			fn(s)
// 			return nil
// 		},
// 		result: nil,
// 	}
// 	return nil
// }
//
// // TryTell 非阻塞尝试
// func (r *Ref) TryTell(fn func(state any)) bool {
// 	select {
// 	case <-r.ctx.Done():
// 		return false
// 	default:
// 	}
//
// 	select {
// 	case r.mailbox <- message{
// 		fn: func(s any) any {
// 			fn(s)
// 			return nil
// 		},
// 		result: nil,
// 	}:
// 		return true
// 	default:
// 		return false
// 	}
// }
//
// // Ask 请求-响应
// func (r *Ref) Ask(ctx context.Context, fn func(state any) any) (any, error) {
// 	select {
// 	case <-r.ctx.Done():
// 		return nil, errors.New("actor stopped")
// 	default:
// 	}
//
// 	result := make(chan any, 1)
// 	select {
// 	case r.mailbox <- message{fn: fn, result: result}:
// 		select {
// 		case res := <-result:
// 			return res, nil
// 		case <-ctx.Done():
// 			return nil, ctx.Err()
// 		}
// 	case <-ctx.Done():
// 		return nil, ctx.Err()
// 	default:
// 		// 邮箱满的情况下立即返回
// 		return nil, context.DeadlineExceeded
// 	}
// }
//
// // Stop 停止该 Actor
// func (r *Ref) Stop() {
// 	r.cancel()
// }
//
// // ID 返回 Actor 唯一标识
// func (r *Ref) ID() string { return r.id }
//
// // System 管理所有 Actor（基于闭包消息模型）
// type System struct {
// 	mu      sync.RWMutex
// 	actors  map[string]*Ref
// 	rootCtx context.Context
// 	cancel  context.CancelFunc
// }
//
// // NewSystem 创建系统
// func NewSystem() *System {
// 	ctx, cancel := context.WithCancel(context.Background())
// 	return &System{
// 		actors:  make(map[string]*Ref),
// 		rootCtx: ctx,
// 		cancel:  cancel,
// 	}
// }
//
// // Spawn 创建 Actor
// func (s *System) Spawn(id string, initialState any, mailboxSize int) (*Ref, error) {
// 	if mailboxSize <= 0 {
// 		mailboxSize = 1024
// 	}
// 	s.mu.Lock()
// 	defer s.mu.Unlock()
// 	if _, exists := s.actors[id]; exists {
// 		return nil, errors.New("actor id already exists: " + id)
// 	}
//
// 	ctx, cancel := context.WithCancel(s.rootCtx)
// 	ref := &Ref{
// 		id:      id,
// 		state:   initialState,
// 		mailbox: make(chan message, mailboxSize),
// 		ctx:     ctx,
// 		cancel:  cancel,
// 	}
// 	s.actors[id] = ref
// 	go ref.loop()
// 	return ref, nil
// }
//
// // Get 获取 Actor
// func (s *System) Get(id string) (*Ref, bool) {
// 	s.mu.RLock()
// 	defer s.mu.RUnlock()
// 	ref, ok := s.actors[id]
// 	return ref, ok
// }
//
// // Stop 停止单个 Actor
// func (s *System) Stop(id string) {
// 	s.mu.Lock()
// 	ref, ok := s.actors[id]
// 	if ok {
// 		delete(s.actors, id)
// 	}
// 	s.mu.Unlock()
// 	if ok {
// 		ref.Stop()
// 	}
// }
//
// // Shutdown 停止所有 Actor
// func (s *System) Shutdown() {
// 	s.cancel()
// 	s.mu.Lock()
// 	actors := s.actors
// 	s.actors = make(map[string]*Ref)
// 	s.mu.Unlock()
// 	for _, ref := range actors {
// 		ref.Stop()
// 	}
// }
