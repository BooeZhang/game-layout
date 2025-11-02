package config

import (
	"fmt"
	"time"
)

// WSConfig WebSocket协议配置
type WSConfig struct {
	Addr              string        `mapstructure:"addr"`               // 监听地址
	Port              int           `mapstructure:"port"`               // 监听端口
	Path              string        `mapstructure:"path"`               // WebSocket路径
	ReadBufferSize    int           `mapstructure:"read_buffer_size"`   // 读缓冲区大小
	WriteBufferSize   int           `mapstructure:"write_buffer_size"`  // 写缓冲区大小
	HandshakeTimeout  time.Duration `mapstructure:"handshake_timeout"`  // 握手超时时间
	EnableCompression bool          `mapstructure:"enable_compression"` // 是否启用压缩
}

// GetAddr 实现 ProtocolConfig 接口
func (c *WSConfig) GetAddr() string { return c.Addr }

// GetPort 实现 ProtocolConfig 接口
func (c *WSConfig) GetPort() int { return c.Port }

// Validate 验证配置
func (c *WSConfig) Validate() error {
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid port: %d", c.Port)
	}
	if c.Addr == "" {
		c.Addr = "0.0.0.0"
	}
	if c.Path == "" {
		c.Path = "/ws"
	}
	if c.ReadBufferSize <= 0 {
		c.ReadBufferSize = 4096
	}
	if c.WriteBufferSize <= 0 {
		c.WriteBufferSize = 4096
	}
	if c.HandshakeTimeout <= 0 {
		c.HandshakeTimeout = 10 * time.Second
	}
	return nil
}

// DefaultWSConfig 默认配置
func DefaultWSConfig() *WSConfig {
	return &WSConfig{
		Addr:              "0.0.0.0",
		Port:              8081,
		Path:              "/ws",
		ReadBufferSize:    4096,
		WriteBufferSize:   4096,
		HandshakeTimeout:  10 * time.Second,
		EnableCompression: true,
	}
}
