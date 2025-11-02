package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"game-layout/pkg/store"

	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/viper"
)

// Config 统一配置结构
type Config struct {
	App      AppConfig  `mapstructure:"app"`
	Gate     GateConfig `mapstructure:"gateway"`
	TCP      TCPConfig  `mapstructure:"tcp"`
	KCP      KCPConfig  `mapstructure:"kcp"`
	WS       WSConfig   `mapstructure:"websocket"`
	Database store.Conf `mapstructure:"database"`

	Auth      AuthConfig      `mapstructure:"auth"`
	RateLimit RateLimitConfig `mapstructure:"rate_limit"`
	Whitelist WhitelistConfig `mapstructure:"whitelist"`
	Logger    LoggerConfig    `mapstructure:"logger"`
	Monitor   MonitorConfig   `mapstructure:"monitor"`
	Redis     RedisConfig     `mapstructure:"redis"`
	RPC       RPCConfig       `mapstructure:"rpc"`
	Hall      any             `mapstructure:"hall"`
}

// AppConfig 应用基础配置
type AppConfig struct {
	Name    string `mapstructure:"name"`
	Version string `mapstructure:"version"`
	Env     string `mapstructure:"env"`
	Debug   bool   `mapstructure:"debug"`
}

// GateWayConfig 服务器配置

// AuthConfig 认证配置
type AuthConfig struct {
	Enabled   bool          `mapstructure:"enabled"`
	Secret    string        `mapstructure:"secret"`
	TokenTTL  time.Duration `mapstructure:"token_ttl"`
	Algorithm string        `mapstructure:"algorithm"`
}

// RateLimitConfig 限流配置
type RateLimitConfig struct {
	Enabled    bool          `mapstructure:"enabled"`
	RPS        int           `mapstructure:"rps"`
	BurstSize  int           `mapstructure:"burst_size"`
	WindowSize time.Duration `mapstructure:"window_size"`
}

// WhitelistConfig 白名单配置
type WhitelistConfig struct {
	Enabled      bool          `mapstructure:"enabled"`
	Type         int           `mapstructure:"type"`          // 1=IP, 2=ConnID, 3=UserID
	Items        []string      `mapstructure:"items"`         // 白名单项列表
	AllowAll     bool          `mapstructure:"allow_all"`     // 是否允许所有（开发模式）
	CheckMode    string        `mapstructure:"check_mode"`    // 检查模式: "strict" 或 "permissive"
	CacheTTL     time.Duration `mapstructure:"cache_ttl"`     // 缓存过期时间
	ExcludeTypes []uint32      `mapstructure:"exclude_types"` // 排除的消息类型
}

// LoggerConfig 日志配置
type LoggerConfig struct {
	Level      string `mapstructure:"level"`
	Format     string `mapstructure:"format"`
	Output     string `mapstructure:"output"`
	MaxSize    int    `mapstructure:"max_size"`
	MaxBackups int    `mapstructure:"max_backups"`
	MaxAge     int    `mapstructure:"max_age"`
	Compress   bool   `mapstructure:"compress"`
}

// MonitorConfig 监控配置
type MonitorConfig struct {
	Enabled     bool   `mapstructure:"enabled"`
	Host        string `mapstructure:"host"`
	Port        int    `mapstructure:"port"`
	MetricsPath string `mapstructure:"metrics_path"`
}

// RedisConfig Redis配置
type RedisConfig struct {
	Host         string        `mapstructure:"host"`
	Port         int           `mapstructure:"port"`
	Password     string        `mapstructure:"password"`
	DB           int           `mapstructure:"db"`
	PoolSize     int           `mapstructure:"pool_size"`
	DialTimeout  time.Duration `mapstructure:"dial_timeout"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout"`
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
}

// RPCConfig RPC配置
type RPCConfig struct {
	Enabled       bool          `mapstructure:"enabled"`
	EtcdEndpoints []string      `mapstructure:"etcd_endpoints"`
	UserName      string        `mapstructure:"username"`
	Password      string        `mapstructure:"password"`
	BasePath      string        `mapstructure:"base_path"`
	Timeout       time.Duration `mapstructure:"timeout"`
}

// ServiceConfig 服务配置
type ServiceConfig struct {
	ID      string `mapstructure:"id"`      // 服务唯一ID
	Name    string `mapstructure:"name"`    // 服务名称
	Address string `mapstructure:"address"` // 服务地址
	Version string `mapstructure:"version"` // 服务版本
}

var globalConfig *Config

// Init 初始化配置
func Init(configPath string) error {
	v := viper.New()
	v.SetConfigFile(configPath)
	v.SetConfigType("toml")
	v.SetEnvPrefix("GAME")
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	if err := v.ReadInConfig(); err != nil {
		return fmt.Errorf("failed to read config: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return fmt.Errorf("failed to unmarshal config: %w", err)
	}

	setDefaults(&cfg)
	globalConfig = &cfg
	return nil
}

// MustInit 初始化配置，失败时panic
func MustInit(configPath string) {
	if err := Init(configPath); err != nil {
		panic(fmt.Sprintf("配置初始化失败: %v", err))
	}
}

// Get 获取全局配置
func Get() *Config {
	if globalConfig == nil {
		panic("config not initialized, call Init() first")
	}
	return globalConfig
}

// FindConfigFile 查找配置文件
func FindConfigFile(filename string) (string, error) {
	paths := []string{
		filename,
		filepath.Join("config", filename),
	}

	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}

	return "", fmt.Errorf("config file %s not found", filename)
}

// GetRedisAddr 获取 Redis 地址
func (c *Config) GetRedisAddr() string {
	return fmt.Sprintf("%s:%d", c.Redis.Host, c.Redis.Port)
}

// IsDevelopment 是否为开发环境
func (c *Config) IsDevelopment() bool {
	return c.App.Env == "development" || c.App.Env == "dev"
}

// UnmarshalKey 将配置中的某个键值解析到结构体中
func (c *Config) UnmarshalKey(key string, out any) error {
	v := viper.New()
	v.SetConfigType("toml")

	// 将配置内容序列化为TOML
	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(c); err != nil {
		return fmt.Errorf("encode config to TOML: %w", err)
	}

	// 解析TOML
	if err := v.ReadConfig(bytes.NewReader(buf.Bytes())); err != nil {
		return fmt.Errorf("read config: %w", err)
	}

	// 解析指定键的子配置
	if v.IsSet(key) {
		return v.UnmarshalKey(key, out)
	}

	return fmt.Errorf("key %s not found in config", key)
}

// setDefaults 设置默认值
func setDefaults(cfg *Config) {
	if cfg.App.Name == "" {
		cfg.App.Name = "game-gateway"
	}
	if cfg.App.Version == "" {
		cfg.App.Version = "1.0.0"
	}
	if cfg.App.Env == "" {
		cfg.App.Env = "development"
	}

	if cfg.Auth.Algorithm == "" {
		cfg.Auth.Algorithm = "HS256"
	}
	if cfg.Auth.TokenTTL == 0 {
		cfg.Auth.TokenTTL = 24 * time.Hour
	}

	if cfg.RateLimit.RPS == 0 {
		cfg.RateLimit.RPS = 100
	}
	if cfg.RateLimit.BurstSize == 0 {
		cfg.RateLimit.BurstSize = 200
	}
	if cfg.RateLimit.WindowSize == 0 {
		cfg.RateLimit.WindowSize = 1 * time.Minute
	}

	if cfg.Logger.Level == "" {
		cfg.Logger.Level = "info"
	}
	if cfg.Logger.Format == "" {
		cfg.Logger.Format = "json"
	}
	if cfg.Logger.Output == "" {
		cfg.Logger.Output = "stdout"
	}

	if cfg.Monitor.Host == "" {
		cfg.Monitor.Host = "0.0.0.0"
	}
	if cfg.Monitor.Port == 0 {
		cfg.Monitor.Port = 8888
	}
	if cfg.Monitor.MetricsPath == "" {
		cfg.Monitor.MetricsPath = "/metrics"
	}
}
