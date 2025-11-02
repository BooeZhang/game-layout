package service

import (
	"context"
	"fmt"

	"game-layout/pkg/log"
	"game-layout/pkg/types"

	"github.com/gogo/protobuf/proto"
)

// Notifier 消息通知器，用于向网关或推送服务发送消息
type Notifier struct {
	bs            *BaseService
	targetService string // 远程网关/推送服务的 RPCX 服务名
}

// NewNotifier 创建一个新的 Notifier 实例
func NewNotifier(bs *BaseService, target string) *Notifier {
	return &Notifier{
		bs:            bs,
		targetService: target,
	}
}

// NotifyPlayer 向单个玩家发送消息
func (n *Notifier) NotifyPlayer(ctx context.Context, playerID string, msgType uint32, payload proto.Message) error {
	return n.send(ctx, []string{playerID}, msgType, payload, false)
}

// NotifyPlayers 向多个玩家发送消息
func (n *Notifier) NotifyPlayers(ctx context.Context, playerIDs []string, msgType uint32, payload proto.Message) error {
	if len(playerIDs) == 0 {
		return nil
	}
	return n.send(ctx, playerIDs, msgType, payload, false)
}

// Broadcast 向所有玩家广播消息
func (n *Notifier) Broadcast(ctx context.Context, msgType uint32, payload proto.Message) error {
	return n.send(ctx, nil, msgType, payload, true)
}

// 发送消息的内部方法
func (n *Notifier) send(ctx context.Context, playerIDs []string, msgType uint32, payload proto.Message, broadcast bool) error {
	raw, err := proto.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload failed: %w", err)
	}
	req := &types.NotifyRequest{
		PlayerIDs: playerIDs,
		MsgType:   msgType,
		Raw:       raw,
		Broadcast: broadcast,
		From:      n.bs.Name,
	}

	xc, err := n.bs.GetOrCreateXClient(n.targetService)
	if err != nil {
		return fmt.Errorf("get xclient failed: %w", err)
	}

	var reply types.NotifyReply
	if err = xc.Call(ctx, "Push", req, &reply); err != nil {
		log.Error().Err(err).Str("targetService", n.targetService).Uint32("msgType", msgType).Msg("notify call failed")
		return err
	}
	if !reply.Success {
		return fmt.Errorf("notify failed: %s", reply.Message)
	}
	return nil
}
