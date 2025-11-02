package middleware

import (
	"context"

	"game-layout/pkg/gateway/codec"
	"game-layout/pkg/gateway/session"
)

// Middleware 中间件接口
type Middleware interface {
	ProcessMessage(ctx context.Context, conn *session.Session, message *codec.Packet) (*codec.Packet, error)
}

// ResponseMiddleware 响应中间件接口
type ResponseMiddleware interface {
	ProcessResponse(ctx context.Context, conn *session.Session, request *codec.Packet, response *codec.Packet, err error)
}
