# 模块文档: 网关 (Gateway)

网关是整个游戏服务器的入口，负责管理所有客户端的物理连接、消息的编解码、以及将消息路由到正确的后端业务服务。

## 主要职责

1.  **连接管理**:

    - 监听指定端口，接受来自客户端的 TCP, WebSocket, KCP 连接。
    - 为每个客户端连接创建一个 `Session` 对象，用于管理连接状态和玩家信息。
    - 处理连接的建立、断开和心跳。

2.  **消息处理**:

    - **解码 (Decode)**: 从 TCP/WebSocket/KCP 流量中读取数据，并按照预定义的协议格式（帧头+Protobuf 消息体）解析成一个完整的消息包 (`Packet`)。
    - **编码 (Encode)**: 将服务器返回的 `Packet` 编码成二进制流，发送给客户端。

3.  **消息路由**:

    - 读取消息包中的 `MsgId`。
    - 根据预先配置的路由规则（通常在 `gateway/router.go` 中定义），决定该消息应由哪个后端服务处理（例如 `HallService`）。
    - 通过 RPC 将消息转发给目标服务。

4.  **中间件 (Middleware)**:

    - 在消息被正式处理之前或之后执行一系列操作，形成一个处理链。
    - `game-layout` 内置了多个常用中间件，位于 `pkg/gateway/middleware/`：
      - `Auth`: 认证中间件，检查玩家是否已登录。
      - `Logger`: 记录每条请求的日志。
      - `RateLimit`: 请求频率限制。
      - `RequestSequencer`: 确保来自同一客户端的请求按顺序处理。

5.  **会话管理 (`Session`)**:
    - `pkg/gateway/session/session.go` 定义了会话对象。
    - `Session` 存储了与客户端连接相关的所有信息，包括：
      - 连接本身 (`net.Conn` 或 `websocket.Conn`)。
      - 玩家的唯一标识 `UID`（登录后绑定）。
      - 其他与玩家状态相关的数据。
    - `Session` 提供了向客户端发送数据的方法 (`Push`, `Response`)。

## 开发注意事项

- **通常无需修改**: 网关被设计为一个通用的基础组件。在绝大多数情况下，你只需要进行配置，而不需要修改其内部代码。

- **添加新的传输协议**:

  - 如果需要支持一种新的传输协议（例如 QUIC），你需要在 `pkg/gateway/transmission/` 目录下实现一个新的 `Transmission` 接口。
  - 参考 `tcp/tcp.go` 或 `websocket/websocket.go` 的实现。
  - 最后在 `gateway/gateway.go` 的 `NewGateway` 中添加启用该协议的方法。

- **自定义中间件**:

  - 如果你需要一个特殊的中间件（例如，检查玩家是否在某个特定状态），可以在 `pkg/gateway/middleware/` 目录下创建一个新的中间件函数。
  - 中间件的签名是 `func(handler Handler) Handler`。
  - 创建后，在 `gateway/service.go` 的 `buildHandlerChain` 方法中将其加入到处理链中。

- **配置**:
  - 网关的监听地址、端口、支持的协议等都在 `config/app.toml` 中配置。
  - 你可以按需启用或禁用 TCP, WebSocket, KCP。

**示例配置 (`config/app.dev.toml`)**:

```toml
# config/app.dev.toml

[tcp]
enabled = true
listen_addr = ":8001"
read_deadline = "15s"
write_deadline = "15s"

[ws]
enabled = true
listen_addr = ":8002"
read_deadline = "15s"
write_deadline = "15s"
path = "/ws"
```

## 启动网关

通过 `cmd/gateway/main.go` 启动网关服务。

```shell
go run ./cmd/gateway/main.go --config=config/app.dev.toml
```

启动后，网关会根据配置监听相应的端口，并等待客户端连接。

---

_该文档由 AI 自动生成。_
