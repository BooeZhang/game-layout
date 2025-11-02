package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"

	"game-layout/pkg/config"
	"game-layout/pkg/gateway"
	"game-layout/pkg/gateway/middleware"
	"game-layout/pkg/kvstore"
	"game-layout/pkg/log"
)

func main() {
	configFile := flag.String("config", "config/app.toml", "配置文件路径")
	flag.Parse()

	// 初始化日志
	log.Info().Msg("🎮 启动游戏网关服务...")

	// 🚀 超简单的配置初始化
	config.MustInit(*configFile)
	cfg := config.Get()

	log.Info().Str("config", *configFile).Msg("✅ 配置加载成功")
	log.Info().Str("env", cfg.App.Env).Bool("debug", cfg.App.Debug).Msg("📋 运行环境")

	// 初始化全局KV存储
	kv, err := kvstore.InitGlobal(kvstore.ETCD, cfg.RPC.EtcdEndpoints, &kvstore.Options{
		ConnectionTimeout: cfg.RPC.Timeout,
		Username:          cfg.RPC.UserName,
		Password:          cfg.RPC.Password,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("failed to initialize global kv store")
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 创建网关配置适配器
	gw := gateway.NewGateway(ctx, cfg)

	// 启用传输协议
	if err := gw.EnableTCP(&cfg.TCP); err != nil {
		log.Fatal().Err(err).Msg("gateway enable TCP failed")
		return
	}
	if err := gw.EnableWebSocket(&cfg.WS); err != nil {
		log.Fatal().Err(err).Msg("gateway enable WebSocket failed")
		return
	}

	// 添加中间件
	whiteList := middleware.NewWhitelistMiddleware(kv)
	gw.Use(whiteList)

	if err := whiteList.Start(); err != nil {
		log.Fatal().Err(err).Msg("failed to start whitelist middleware")
	}

	// 启动网关
	if err := gw.Start(); err != nil {
		log.Fatal().Err(err).Msg("failed to start gateway")
		return
	}

	// 等待退出信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	log.Info().Msg("gateway is running, press Ctrl+C to exit")
	<-sigCh

	// 优雅停止
	log.Info().Msg("shutting down gateway...")
	if err := gw.Stop(); err != nil {
		log.Error().Err(err).Msg("error stopping gateway")
	}
	_ = whiteList.Stop()
	log.Info().Msg("gateway stopped")
}
