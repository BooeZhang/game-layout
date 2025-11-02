package listener

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"game-layout/pkg/log"
	"game-layout/pkg/network/protocol"

	"github.com/gorilla/websocket"
)

// WebSocketListener WebSocket协议监听器
type WebSocketListener struct {
	*BaseListener
	server   *http.Server
	upgrader websocket.Upgrader
}

// NewWebSocketListener 创建WebSocket监听器
func NewWebSocketListener(path, address string, handler protocol.ProtocolHandler, manager NetworkManager) *WebSocketListener {
	l := &WebSocketListener{
		BaseListener: NewBaseListener(protocol.ProtocolWebSocket, address, handler, manager),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
	mux := http.NewServeMux()
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	mux.Handle(path, protocol.NewWebSocketHandler().WithOnConnect(l.onConnect))
	l.server = &http.Server{Addr: address, Handler: mux}
	return l
}

// Start 启动WebSocket监听器
func (l *WebSocketListener) Start() error {
	go func() {
		if err := l.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("WebSocketListener start error")
		}
	}()
	log.Info().Str("address", l.address).Msg("WebSocket listener started")
	return nil
}

// Stop 停止WebSocket监听器
func (l *WebSocketListener) Stop() error {
	if err := l.BaseListener.Stop(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return l.server.Shutdown(ctx)
}
