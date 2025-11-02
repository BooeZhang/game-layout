package actor

// import (
// 	"context"

// 	"game-layout/pkg/log"
// 	"game-layout/pkg/model"
// )

// // player actor 消息
// type message struct {
// 	fn     func(player *model.Player) any
// 	result chan any
// }

// // PlayerActor 玩家Actor
// type PlayerActor struct {
// 	playerID string
// 	mailbox  chan message
// 	data     *model.Player
// 	ctx      context.Context
// 	cancel   context.CancelFunc
// }

// // NewPlayerActor 创建玩家Actor
// func NewPlayerActor(playerID string) *PlayerActor {
// 	ctx, cancel := context.WithCancel(context.Background())
// 	actor := &PlayerActor{
// 		playerID: playerID,
// 		mailbox:  make(chan message, 1024), // 缓冲1024条消息
// 		data:     &model.Player{},
// 		ctx:      ctx,
// 		cancel:   cancel,
// 	}

// 	// 启动消息处理循环
// 	go actor.processMessages()
// 	return actor
// }

// // processMessages 处理消息，单线程处理
// func (a *PlayerActor) processMessages() {
// 	for {
// 		select {
// 		case msg := <-a.mailbox:
// 			a.handleMessage(msg)
// 		case <-a.ctx.Done():
// 			// drain 剩余消息
// 			for {
// 				select {
// 				case msg := <-a.mailbox:
// 					a.handleMessage(msg)
// 				default:
// 					return
// 				}
// 			}
// 		}
// 	}
// }

// // handleMessage 包含 panic 防护与条件返回
// func (a *PlayerActor) handleMessage(msg message) {
// 	var res any
// 	func() {
// 		defer func() {
// 			if r := recover(); r != nil {
// 				log.Error().Interface("recover", r).Str("player_id", a.playerID).Msg("player actor panic recovered")
// 				res = nil
// 			}
// 		}()
// 		res = msg.fn(a.data)
// 	}()
// 	if msg.result != nil {
// 		// result 通道容量为1，保证不会阻塞 actor 主循环
// 		msg.result <- res
// 	}
// }

// // Tell 发送消息（不需要返回结果）
// func (a *PlayerActor) Tell(fn func(player *model.Player)) {
// 	a.mailbox <- message{
// 		fn: func(data *model.Player) any {
// 			fn(data)
// 			return nil
// 		},
// 		result: nil,
// 	}
// }

// // TryTell 非阻塞尝试发送（返回是否成功）
// func (a *PlayerActor) TryTell(fn func(player *model.Player)) bool {
// 	select {
// 	case a.mailbox <- message{
// 		fn: func(data *model.Player) any {
// 			fn(data)
// 			return nil
// 		},
// 		result: nil,
// 	}:
// 		return true
// 	default:
// 		return false
// 	}
// }

// // Ask 发送消息并等待结果
// func (a *PlayerActor) Ask(ctx context.Context, fn func(player *model.Player) any) (any, error) {
// 	result := make(chan any, 1)
// 	select {
// 	case a.mailbox <- message{fn: fn, result: result}:
// 		// 等待结果或超时
// 		select {
// 		case res := <-result:
// 			return res, nil
// 		case <-ctx.Done():
// 			return nil, ctx.Err()
// 		}
// 	case <-ctx.Done():
// 		return nil, ctx.Err()
// 	default:
// 		return nil, context.DeadlineExceeded
// 	}
// }

// // Stop 停止Actor
// func (a *PlayerActor) Stop() {
// 	a.cancel()
// }
