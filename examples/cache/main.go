package main

import (
	"flag"
	"fmt"
	"time"

	"game-layout/pkg/cache"
	"game-layout/pkg/config"
	"game-layout/pkg/log"
	"game-layout/pkg/model"
	"game-layout/pkg/store"
)

func main() {
	fmt.Println("===== 缓存模块使用示例 =====")

	configFile := flag.String("config", "config/app.toml", "配置文件路径")
	flag.Parse()

	// 初始化日志
	log.Info().Msg("🎮 启动游戏网关服务...")

	// 🚀 超简单的配置初始化
	config.MustInit(*configFile)
	cfg := config.Get()

	log.Info().Str("config", *configFile).Msg("✅ 配置加载成功")
	log.Info().Str("env", cfg.App.Env).Bool("debug", cfg.App.Debug).Msg("📋 运行环境")
	dbStore := store.NewStore(cfg.Database.DbName, cfg.Database.DbURL, cfg.Database.DbMaxSessionNum)

	playerCache := cache.NewManager[int64, *model.Player](dbStore.Player)
	playerCache.ShardCapacity = 2 // 每个分片只能存2个玩家
	playerCache.SaveInterval = 5 * time.Second

	// 创建玩家 101
	fmt.Println("--- 创建玩家 101 ---")
	player101 := model.NewPlayer(101, "Alice", 1)
	if err := playerCache.Create(player101); err != nil {
		panic(err)
	}
	fmt.Printf("成功创建玩家: %s\n", player101.Name)

	// 获取玩家 101
	fmt.Println("\n--- 获取玩家 101 ---")
	p, err := playerCache.Get(101)
	if err != nil {
		panic(err)
	}
	fmt.Printf("从缓存中获取到玩家: %s, key: %d\n", p.Name, p.ID)

	// 更新玩家 101
	fmt.Println("\n--- 更新玩家 101 ---")
	err = playerCache.Update(101, func(p *model.Player, dirtyPath cache.DirtyPath) error {
		p.Name = "Alice_Updated"

		dirtyPath.MarkDirtyPath("name", p.Name)
		// 标记具体的脏路径
		return nil
	})
	if err != nil {
		panic(err)
	}
	p, _ = playerCache.Get(101)
	fmt.Printf("更新后，玩家 %s 的等级为: %d, 版本号: %d\n", p.Name, p.ID, p.GetVersion())

	// 等待异步保存完成
	fmt.Println("\n--- 等待异步批量保存 ---")
	fmt.Println("等待6秒，让后台协程自动保存脏数据...")

	select {}
}
