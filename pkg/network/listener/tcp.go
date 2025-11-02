package listener

import (
	"fmt"
	"net"

	"game-layout/pkg/log"
	"game-layout/pkg/network/protocol"
)

// TCPListener TCP协议监听器
type TCPListener struct {
	*BaseListener
	listener net.Listener
}

// NewTCPListener 创建TCP监听器
func NewTCPListener(address string, handler protocol.ProtocolHandler, manager NetworkManager) *TCPListener {
	return &TCPListener{
		BaseListener: NewBaseListener(protocol.ProtocolTCP, address, handler, manager),
	}
}

// Start 启动TCP监听器
func (l *TCPListener) Start() error {
	var err error
	l.listener, err = net.Listen("tcp", l.address)
	if err != nil {
		return fmt.Errorf("failed to start TCP listener: %v", err)
	}

	log.Info().Str("address", l.address).Msg("TCP listener started")
	go l.acceptLoop()
	return nil
}

// Stop 停止TCP监听器
func (l *TCPListener) Stop() error {
	if l.listener != nil {
		if err := l.listener.Close(); err != nil {
			log.Error().Err(err).Msg("failed to close TCP listener")
			return err
		}
	}
	return l.BaseListener.Stop()
}

// acceptLoop 处理传入的TCP连接
func (l *TCPListener) acceptLoop() {
	l.wg.Add(1)
	defer l.wg.Done()

	if l.protocolHandler == nil {
		log.Error().Str("protocol", string(protocol.ProtocolTCP)).Msg("no handler found for protocol")
		return
	}

	for {
		select {
		case <-l.stopCh:
			return
		default:
			conn, err := l.listener.Accept()
			if err != nil {
				log.Error().Err(err).Msg("error accepting TCP connection")
				select {
				case <-l.stopCh:
					return
				default:
					// 继续接受下一个连接
					continue
				}
			}

			// 使用协议处理器处理连接
			go func(c net.Conn) {
				err := l.protocolHandler.HandleConnection(c, l.onConnect)
				if err != nil {
					log.Error().Err(err).Msg("error handling TCP connection")
					defer func() {
						if err := c.Close(); err != nil {
							log.Error().Err(err).Msg("error closing TCP connection")
						}
					}()

				}
			}(conn)
		}
	}
}
