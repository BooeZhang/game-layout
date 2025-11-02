package config

import "fmt"

// KCPConfig KCP协议配置
type KCPConfig struct {
	Addr           string `mapstructure:"addr"`             // 监听地址
	Port           int    `mapstructure:"port"`             // 监听端口
	DataShards     int    `mapstructure:"data_shards"`      // FEC数据分片
	ParityShards   int    `mapstructure:"parity_shards"`    // FEC冗余分片
	NoDelay        int    `mapstructure:"no_delay"`         // 是否启用 nodelay模式
	Interval       int    `mapstructure:"interval"`         // 协议内部工作的 interval
	Resend         int    `mapstructure:"resend"`           // 快速重传模式
	NoCongestion   int    `mapstructure:"no_congestion"`    // 是否关闭流控
	SendWindowSize int    `mapstructure:"send_window_size"` // 发送窗口大小
	RecvWindowSize int    `mapstructure:"recv_window_size"` // 接收窗口大小
	MTU            int    `mapstructure:"mtu"`              // 最大传输单元
	BufferSize     int    `mapstructure:"buffer_size"`      // 缓冲区大小
}

// GetAddr 实现 ProtocolConfig 接口
func (c *KCPConfig) GetAddr() string { return c.Addr }

// GetPort 实现 ProtocolConfig 接口
func (c *KCPConfig) GetPort() int { return c.Port }

// Validate 验证配置
func (c *KCPConfig) Validate() error {
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid port: %d", c.Port)
	}
	if c.Addr == "" {
		c.Addr = "0.0.0.0"
	}
	if c.DataShards <= 0 {
		c.DataShards = 10
	}
	if c.ParityShards <= 0 {
		c.ParityShards = 3
	}
	if c.MTU <= 0 {
		c.MTU = 1400
	}
	if c.BufferSize <= 0 {
		c.BufferSize = 4096
	}
	if c.SendWindowSize <= 0 {
		c.SendWindowSize = 128
	}
	if c.RecvWindowSize <= 0 {
		c.RecvWindowSize = 128
	}
	return nil
}

// DefaultKCPConfig 默认配置
func DefaultKCPConfig() *KCPConfig {
	return &KCPConfig{
		Addr:           "0.0.0.0",
		Port:           8082,
		DataShards:     10,
		ParityShards:   3,
		NoDelay:        1,
		Interval:       10,
		Resend:         2,
		NoCongestion:   1,
		SendWindowSize: 128,
		RecvWindowSize: 128,
		MTU:            1400,
		BufferSize:     4096,
	}
}
