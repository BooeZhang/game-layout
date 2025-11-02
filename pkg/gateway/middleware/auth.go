package middleware

import (
	"context"
	"errors"
	"time"

	"game-layout/pkg/log"
	"game-layout/pkg/network/codec"
	"game-layout/pkg/network/connection"
)

// AuthConfig 认证中间件配置
type AuthConfig struct {
	Enabled     bool          `json:"enabled"`
	TokenSecret string        `json:"token_secret"`
	TokenTTL    time.Duration `json:"token_ttl"`
	WhiteList   []uint32      `json:"white_list"` // 白名单消息类型，不需要认证
}

// AuthMiddleware 认证中间件
type AuthMiddleware struct {
	config *AuthConfig
}

// NewAuthMiddleware 创建认证中间件
func NewAuthMiddleware(config *AuthConfig) *AuthMiddleware {
	if config == nil {
		config = &AuthConfig{
			Enabled:     false,
			TokenSecret: "default_secret",
			TokenTTL:    time.Hour * 24,
			WhiteList:   []uint32{1001, 1002}, // 登录、注册消息
		}
	}
	return &AuthMiddleware{
		config: config,
	}
}

// ProcessMessage 处理消息认证
func (m *AuthMiddleware) ProcessMessage(ctx context.Context, conn *connection.Connection, message *codec.Message) (*codec.Message, error) {
	if !m.config.Enabled {
		return message, nil
	}

	// 检查是否在白名单中
	if m.isInWhiteList(message.Header.Type) {
		return message, nil
	}

	// 检查用户是否已认证
	if !m.isAuthenticated(conn) {
		log.Debug().
			Uint32("msg_type", message.Header.Type).
			Str("conn_id", conn.ID()).
			Msg("message requires authentication")

		return nil, errors.New("authentication required")
	}

	// 检查令牌是否有效
	if !m.isTokenValid(conn) {
		log.Debug().
			Str("conn_id", conn.ID()).
			Msg("token expired or invalid")

		return nil, errors.New("token expired or invalid")
	}

	return message, nil
}

// isInWhiteList 检查消息类型是否在白名单中
func (m *AuthMiddleware) isInWhiteList(msgType uint32) bool {
	for _, whiteType := range m.config.WhiteList {
		if msgType == whiteType {
			return true
		}
	}
	return false
}

// isAuthenticated 检查连接是否已认证
func (m *AuthMiddleware) isAuthenticated(conn *connection.Connection) bool {
	// 从连接上下文中获取认证状态
	if userID, exists := conn.GetMetadata("user_id"); exists && userID != nil {
		return true
	}
	return false
}

// isTokenValid 检查令牌是否有效
func (m *AuthMiddleware) isTokenValid(conn *connection.Connection) bool {
	// 从连接上下文中获取令牌时间戳
	if tokenTime, exists := conn.GetMetadata("token_time"); exists && tokenTime != nil {
		if timestamp, ok := tokenTime.(int64); ok {
			return time.Now().Unix()-timestamp < int64(m.config.TokenTTL.Seconds())
		}
	}
	return false
}

// AuthenticateUser 认证用户
func (m *AuthMiddleware) AuthenticateUser(conn *connection.Connection, userID string, token string) error {
	// 验证令牌逻辑（简化版）
	if token == "" {
		return errors.New("empty token")
	}

	// 设置用户数据到连接上下文
	conn.SetMetadata("user_id", userID)
	conn.SetMetadata("token", token)
	conn.SetMetadata("token_time", time.Now().Unix())

	log.Info().
		Str("user_id", userID).
		Str("conn_id", conn.ID()).
		Msg("user authenticated successfully")

	return nil
}

// Logout 用户登出
func (m *AuthMiddleware) Logout(conn *connection.Connection) {
	conn.SetMetadata("user_id", nil)
	conn.SetMetadata("token", nil)
	conn.SetMetadata("token_time", nil)

	log.Info().
		Str("conn_id", conn.ID()).
		Msg("user logged out")
}

// GetUserID 获取用户ID
func (m *AuthMiddleware) GetUserID(conn *connection.Connection) string {
	if userID, exists := conn.GetMetadata("user_id"); exists && userID != nil {
		if id, ok := userID.(string); ok {
			return id
		}
	}
	return ""
}
