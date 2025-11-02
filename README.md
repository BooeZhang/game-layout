# 游戏服务器布局 (game-layout)

这是一个基于 Go 语言构建的、可扩展的、高性能的游戏服务器后端基础架构。项目采用微服务思想，将网关（Gateway）与业务逻辑（如大厅 Hall）分离，并通过 RPC 进行内部通信。此布局旨在提供一个稳定、可维护且易于扩展的开发起点。

## 核心技术栈

- **编程语言**: Go (1.25+)
- **网络通信**:
  - **客户端 -> 网关**: 支持 TCP, WebSocket, KCP
  - **服务间通信**: RPC (基于 [smallnest/rpcx](https://github.com/smallnest/rpcx))
- **配置管理**: [spf13/viper](https://github.com/spf13/viper) (支持 TOML 文件格式)
- **日志**: [rs/zerolog](https://github.com/rs/zerolog)
- **API 定义**: Protocol Buffers (Protobuf)
- **服务发现与注册**: Etcd

## 项目架构

项目遵循标准的 Go 项目布局，主要目录结构如下：

- **/api**: 存放 API 定义文件，主要是 Protobuf (`.proto`) 文件。
  - `/proto/v1`: v1 版本的协议定义。
- **/cmd**: 项目的主入口，每个子目录代表一个可独立编译运行的服务。
  - `/gateway`: 游戏网关服务，处理客户端连接和消息转发。
  - `/hall`: 大厅服务，处理核心业务逻辑。
- **/config**: 存放服务的配置文件（如 `app.toml`）。
- **/internal**: 存放各个服务的内部实现代码，外部无法直接引用。
  - `/hall`: 大厅服务的具体实现。
- **/pkg**: 存放项目共享的公共库和核心模块。
  - `/actor`: 简易的 Actor 模型实现。
  - `/cache`: 缓存管理。
  - `/config`: 配置加载与管理模块。
  - `/gateway`: 网关核心逻辑，包括会话管理、路由、中间件等。
  - `/log`: 日志模块封装。
  - `/messagebus`: 消息总线接口与实现。
  - `/network`: 底层网络封装，包括连接、监听、编解码等。
  - `/protocol`: 由 Protobuf 生成的 Go 代码。
  - `/service`: 服务抽象与辅助工具。
  - `/store`: 数据存储相关模块。
- **/scripts**: 存放辅助脚本（如测试、构建等）。
- **/gen.bat**: 用于从 `.proto` 文件生成 Go 代码的批处理脚本。

## 开发流程

### 1. 环境准备

- 安装 Go (版本 1.25 或更高)。
- 安装 Protobuf 编译器 `protoc`。
- 安装 Go 相关的 `protoc` 插件：
  ```shell
  go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
  go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
  ```

### 2. 定义/修改 API

1.  在 `api/proto/v1/` 目录下创建或修改 `.proto` 文件。
2.  运行根目录下的 `gen.bat` 脚本，自动生成或更新 Go 代码到 `pkg/protocol/v1/` 目录。

    ```shell
    .\gen.bat
    ```

### 3. 编写业务逻辑

- **大厅服务**: 在 `internal/hall/` 目录下实现具体的业务逻辑，例如处理登录、匹配、聊天等。
- **公共模块**: 如果需要跨服务复用，可以在 `pkg/` 目录下开发新的公共模块。

### 4. 配置服务

修改 `config/app.dev.toml` 文件，配置服务监听的地址、数据库连接、日志级别等。

### 5. 启动服务

本项目包含多个服务，需要分别启动。

- **启动网关服务**:

  ```shell
  go run ./cmd/gateway/main.go --config=config/app.dev.toml
  ```

- **启动大厅服务**:
  ```shell
  go run ./cmd/hall/main.go --config=config/app.dev.toml
  ```

## API 文档

API 通过 Protobuf 进行定义，源文件位于 `api/proto/v1/`。每个 `.proto` 文件即是其对应模块的 API 文档。

- `common.proto`: 定义公共的数据结构。
- `msgid.proto`: 定义所有消息的唯一 ID (Message ID)。
- `notify.proto`: 定义服务器主动推送给客户端的通知类消息。

开发者应直接阅读 `.proto` 文件来理解 API 的结构、请求参数和返回值。

---

_该 README 由 AI 自动生成。_
