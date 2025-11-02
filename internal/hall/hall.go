package hall

import (
	"context"
	"errors"
	"fmt"
	"time"

	"game-layout/pkg/actor"
	"game-layout/pkg/cache"
	"game-layout/pkg/config"
	"game-layout/pkg/log"
	"game-layout/pkg/model"
	"game-layout/pkg/service"
	"game-layout/pkg/store"
	"game-layout/pkg/types"
)

const (
	// 消息类型常量
	MsgTypeLogin  = 1001
	MsgTypeLogout = 1002
)

// Model 大厅服务
type Model struct {
	*service.BaseService
	playerCache  *cache.Manager[string, *model.Player]
	actorManager *actor.Manager[*model.Player]
}

// NewHallService 创建大厅服务
func NewHallService(cfg *config.Config, srvCfg *config.ServiceConfig) *Model {
	baseService := service.NewBaseService(cfg, srvCfg)

	// 初始化数据库存储
	dbStore := store.NewStore(cfg.Database.DbName, cfg.Database.DbURL, cfg.Database.DbMaxSessionNum)

	// 初始化玩家缓存管理器
	playerCache := cache.NewManager[string, *model.Player](dbStore.Player)
	playerCache.SaveInterval = 5 * time.Second // 配置缓存回写间隔
	playerCache.SaveBatchSize = 100

	hall := &Model{
		BaseService:  baseService,
		playerCache:  playerCache,
		actorManager: actor.NewManager[*model.Player](),
	}

	// 在创建实例后注册路由
	hall.registerRoutes()

	return hall
}

// 获取或创建玩家 Actor
func (hall *Model) getOrCreateActor(ctx context.Context, uid string) (*actor.Ref[*model.Player], error) {
	// 尝试获取已存在的 actor
	actorID := "player:" + uid
	if act, ok := hall.actorManager.GetTyped(actorID); ok {
		return act, nil
	}

	playerData, err := hall.playerCache.Load(ctx, uid)
	if err != nil {
		return nil, errors.New("player data not found, created new entry")
	}

	ref, err := hall.actorManager.SpawnTyped(actorID, playerData, 128, nil)
	if err != nil {
		// 并发情况下，可能另一个请求已经创建了 Actor，再次尝试获取
		if act, ok := hall.actorManager.GetTyped(actorID); ok {
			return act, nil
		}
		return nil, fmt.Errorf("failed to spawn player actor: %w", err)
	}

	return ref, nil
}

// 注册所有预定义的路由
func (hall *Model) registerRoutes() {
	// 初始化阶段注册路由
	hall.RegisterRoute(MsgTypeLogin, hall.Login)
	hall.RegisterRoute(MsgTypeLogout, hall.Logout)
}

type Args struct {
	A int
	B int
}

type Reply struct {
	C int
}

// Login 处理用户登录请求
func (hall *Model) Login(ctx context.Context, args *types.Req, reply *types.Resp) error {
	// 真实的登录处理逻辑
	log.Info().Msg("用户登录处理逻辑执行")
	playerActor, err := hall.getOrCreateActor(ctx, args.ConnID)
	if err != nil {
		log.Error().Err(err).Str("uid", args.ConnID).Msg("获取玩家 Actor 失败")
		return err
	}
	// 通过 Actor 异步、安全地修改玩家数据
	// Tell 是一个单向消息，不关心返回结果
	err = playerActor.Tell(func(state **model.Player) {
		player := *state
		// 这个闭包内的代码将在 Actor 的 goroutine 中串行执行
		// player 参数是 Actor 维护的状态
		log.Info().Str("name", player.Name).Msg("Actor 内部: 准备更新玩家信息")

		// 使用 cache.Manager 来更新数据，它会处理脏标记
		_ = hall.playerCache.Update(player.GetKey(), func(p *model.Player, dirty cache.DirtyPath) error {
			p.Name = p.Name + "!"
			dirty.MarkDirtyPath("name", p.Name) // 标记 name 字段为脏
			return nil
		})
	})
	if err != nil {
		log.Error().Err(err).Str("conn_id", args.ConnID).Msg("发送消息到玩家 Actor 失败")
		return err
	}

	reply.Raw = []byte(fmt.Sprintf(`{"status": "ok", "message": "welcome player %s"}`, args.ConnID))
	return nil
}

func (hall *Model) Logout(ctx context.Context, args *types.Req, reply *types.Resp) error {
	// 登出处理逻辑
	return nil
}
