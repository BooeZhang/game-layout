package config

import (
	"fmt"
	"time"
)

// TCPConfig TCP协议配置
type TCPConfig struct {
	Addr            string        `mapstructure:"addr"`              // 监听地址
	Port            int           `mapstructure:"port"`              // 监听端口
	Multicore       bool          `mapstructure:"multicore"`         // 是否多核
	NumEventLoop    int           `mapstructure:"num_event_loop"`    // 事件循环数量
	ReadBufferSize  int           `mapstructure:"read_buffer_size"`  // 读缓冲区大小
	WriteBufferSize int           `mapstructure:"write_buffer_size"` // 写缓冲区大小
	TCPKeepAlive    time.Duration `mapstructure:"tcp_keep_alive"`    // TCP保活时间
	ReusePort       bool          `mapstructure:"reuse_port"`        // 是否端口复用
	MaxPoolCap      int           `mapstructure:"max_pool_cap"`      // 连接池最大容量
}

// GetAddr 实现 ProtocolConfig 接口
func (c *TCPConfig) GetAddr() string { return c.Addr }

// GetPort 实现 ProtocolConfig 接口
func (c *TCPConfig) GetPort() int { return c.Port }

// Validate 验证配置
func (c *TCPConfig) Validate() error {
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid port: %d", c.Port)
	}
	if c.Addr == "" {
		c.Addr = "0.0.0.0"
	}
	if c.ReadBufferSize <= 0 {
		c.ReadBufferSize = 64 * 1024
	}
	if c.WriteBufferSize <= 0 {
		c.WriteBufferSize = 64 * 1024
	}
	if c.TCPKeepAlive <= 0 {
		c.TCPKeepAlive = 5 * time.Minute
	}

	if c.MaxPoolCap <= 0 {
		c.MaxPoolCap = 1000
	}

	return nil
}

// DefaultTCPConfig 默认配置
func DefaultTCPConfig() *TCPConfig {
	return &TCPConfig{
		Addr:            "0.0.0.0",
		Port:            8080,
		Multicore:       true,
		NumEventLoop:    0, // 0 表示使用 CPU 核心数
		ReadBufferSize:  64 * 1024,
		WriteBufferSize: 64 * 1024,
		TCPKeepAlive:    5 * time.Minute,
		ReusePort:       true,
		MaxPoolCap:      1000,
	}
}
