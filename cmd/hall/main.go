package main

import (
	"flag"
	"os"
	"os/signal"
	"syscall"

	"game-layout/internal/hall"
	"game-layout/pkg/config"
	"game-layout/pkg/log"
)

func main() {
	// 解析命令行参数
	var configFile = flag.String("config", "config/app.toml", "配置文件路径")
	flag.Parse()

	// 初始化日志
	log.Info().Msg("🎮 启动大厅服务...")

	// 加载配置文件
	config.MustInit(*configFile)
	cfg := config.Get()

	log.Info().Str("config", *configFile).Msg("✅ 配置加载成功")
	log.Info().Str("env", cfg.App.Env).Bool("debug", cfg.App.Debug).Msg("📋 运行环境")

	hallConfig := &config.ServiceConfig{
		ID:      "hall-service-001",
		Name:    "HallService",
		Address: "",
		Version: "",
	}
	if err := cfg.UnmarshalKey("hall", hallConfig); err != nil {
		log.Fatal().Err(err).Msg("解析大厅服务配置失败")
	}
	// 创建大厅服务实例
	log.Info().Msgf("正在启动 %s 服务，地址: %s", hallConfig.Name, hallConfig.Address)

	hallService := hall.NewHallService(cfg, hallConfig)
	hallService.RegisterService(hallService)

	// 启动服务
	if err := hallService.Start(); err != nil {
		log.Fatal().Err(err).Msg("启动大厅服务失败")
		return
	}

	// 等待退出信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	// 优雅退出
	log.Info().Msg("正在关闭大厅服务...")
	_ = hallService.Stop()
}
