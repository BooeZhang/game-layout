package gateway

import (
	"context"

	"game-layout/pkg/types"
)

// NotifyPlayer 是用于标识通知目标为玩家的空结构体
type NotifyPlayer struct{}

func (n *NotifyPlayer) Push(ctx context.Context, req *types.NotifyRequest, reply *types.NotifyReply) error {
	if req == nil {
		reply.Success = false
		reply.Message = "nil request"
		return nil
	}

	if !req.Broadcast && len(req.PlayerIDs) == 0 {
		reply.Success = false
		reply.Message = "empty player list"
		return nil
	}

	// 获取 gateway 实例
	gw := GetGateway()
	// 广播
	if req.Broadcast {
		if err := gw.Broadcast(req.MsgType, req.Raw); err != nil {
			reply.Success = false
			reply.Message = err.Error()
			return nil
		}
		reply.Success = true
		return nil
	}
	if err := gw.BroadcastToIDs(req.PlayerIDs, req.MsgType, req.Raw); err != nil {
		reply.Success = false
		reply.Message = err.Error()
		return nil
	}

	reply.Success = true

	return nil
}
