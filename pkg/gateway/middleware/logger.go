package middleware

import (
	"context"
	"time"

	"game-layout/pkg/log"
	"game-layout/pkg/network/codec"
	"game-layout/pkg/network/connection"
)

// LoggerConfig 日志中间件配置
type LoggerConfig struct {
	Enabled        bool     `json:"enabled"`
	LogLevel       string   `json:"log_level"`        // debug, info, warn, error
	LogRequest     bool     `json:"log_request"`      // 是否记录请求
	LogResponse    bool     `json:"log_response"`     // 是否记录响应
	LogSlowRequest bool     `json:"log_slow_request"` // 是否记录慢请求
	SlowThreshold  int      `json:"slow_threshold"`   // 慢请求阈值(毫秒)
	ExcludeTypes   []uint32 `json:"exclude_types"`    // 排除的消息类型
}

// LoggerMiddleware 日志中间件
type LoggerMiddleware struct {
	config *LoggerConfig
}

// NewLoggerMiddleware 创建日志中间件
func NewLoggerMiddleware(config *LoggerConfig) *LoggerMiddleware {
	if config == nil {
		config = &LoggerConfig{
			Enabled:        true,
			LogLevel:       "info",
			LogRequest:     true,
			LogResponse:    false,
			LogSlowRequest: true,
			SlowThreshold:  1000,       // 1秒
			ExcludeTypes:   []uint32{}, // 心跳消息
		}
	}
	return &LoggerMiddleware{
		config: config,
	}
}

// ProcessMessage 处理消息日志记录
func (m *LoggerMiddleware) ProcessMessage(ctx context.Context, conn *connection.Connection, message *codec.Message) (*codec.Message, error) {
	if !m.config.Enabled {
		return message, nil
	}

	// 检查是否需要排除该消息类型
	if m.shouldExclude(message.Header.Type) {
		return message, nil
	}

	startTime := time.Now()

	// 记录请求日志
	if m.config.LogRequest {
		m.logRequest(conn, message)
	}

	// 在上下文中记录开始时间，用于后续计算耗时
	ctx = context.WithValue(ctx, "request_start_time", startTime)

	return message, nil
}

// ProcessResponse 处理响应日志记录
func (m *LoggerMiddleware) ProcessResponse(ctx context.Context, conn *connection.Connection, request *codec.Message, response *codec.Message, err error) {
	if !m.config.Enabled {
		return
	}

	// 检查是否需要排除该消息类型
	if m.shouldExclude(request.Header.Type) {
		return
	}

	// 计算处理耗时
	var duration time.Duration
	if startTime, ok := ctx.Value("request_start_time").(time.Time); ok {
		duration = time.Since(startTime)
	}

	// 记录响应日志
	if m.config.LogResponse {
		m.logResponse(conn, request, response, err, duration)
	}

	// 记录慢请求
	if m.config.LogSlowRequest && duration.Milliseconds() > int64(m.config.SlowThreshold) {
		m.logSlowRequest(conn, request, duration)
	}
}

// logRequest 记录请求日志
func (m *LoggerMiddleware) logRequest(conn *connection.Connection, message *codec.Message) {
	log.Info().
		Str("conn_id", conn.ID()).
		Str("remote_addr", conn.GetRemoteIP()).
		Uint32("msg_type", message.Header.Type).
		Uint64("msg_id", message.GetID()).
		Int("data_size", len(message.Data)).
		Msg("request received")
}

// logResponse 记录响应日志
func (m *LoggerMiddleware) logResponse(conn *connection.Connection, request *codec.Message, response *codec.Message, err error, duration time.Duration) {
	event := log.Info().
		Str("conn_id", conn.ID()).
		Uint32("req_type", request.Header.Type).
		Uint64("req_id", request.GetID()).
		Int64("duration_ms", duration.Milliseconds())

	if err != nil {
		event = event.Err(err).Str("status", "error")
	} else {
		event = event.Str("status", "success")
		if response != nil {
			event = event.
				Uint32("resp_type", response.Header.Type).
				Uint64("resp_id", response.GetID()).
				Int("resp_size", len(response.Data))
		}
	}

	event.Msg("request processed")
}

// logSlowRequest 记录慢请求
func (m *LoggerMiddleware) logSlowRequest(conn *connection.Connection, message *codec.Message, duration time.Duration) {
	log.Warn().
		Str("conn_id", conn.ID()).
		Str("remote_addr", conn.GetRemoteIP()).
		Uint32("msg_type", message.Header.Type).
		Uint64("msg_id", message.GetID()).
		Int64("duration_ms", duration.Milliseconds()).
		Int("threshold_ms", m.config.SlowThreshold).
		Msg("slow request detected")
}

// shouldExclude 检查是否应该排除该消息类型
func (m *LoggerMiddleware) shouldExclude(msgType uint32) bool {
	for _, excludeType := range m.config.ExcludeTypes {
		if msgType == excludeType {
			return true
		}
	}
	return false
}

// SetLogLevel 设置日志级别
func (m *LoggerMiddleware) SetLogLevel(level string) {
	m.config.LogLevel = level
}

// GetStats 获取日志统计
func (m *LoggerMiddleware) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"enabled":          m.config.Enabled,
		"log_level":        m.config.LogLevel,
		"log_request":      m.config.LogRequest,
		"log_response":     m.config.LogResponse,
		"log_slow_request": m.config.LogSlowRequest,
		"slow_threshold":   m.config.SlowThreshold,
		"exclude_types":    m.config.ExcludeTypes,
	}
}
