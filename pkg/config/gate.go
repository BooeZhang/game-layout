package config

import "time"

// GateConfig 网关配置
type GateConfig struct {
	GatewayID      string        `mapstructure:"gateway_id"`      // 网关ID
	IdleTimeout    time.Duration `mapstructure:"idle_timeout"`    // 会话空闲超时时间
	MaxConnections int           `mapstructure:"max_connections"` // 最大连接数
	RPCAddress     string        `mapstructure:"rpc_address"`     // RPC服务地址
}

// GetGateRPCAddress 获取网关 RPC 地址
func (c *GateConfig) GetGateRPCAddress() string {
	return c.RPCAddress
}
