# 开发工作流

本文档描述了在 `game-layout` 项目中进行开发、构建和部署的典型工作流程。

## 1. 环境搭建

在开始之前，请确保你的开发环境满足以下要求：

- **Go**: 版本 1.25 或更高。
- **Protobuf 编译器 (`protoc`)**: 用于从 `.proto` 文件生成代码。
- **Git**: 用于版本控制。

### 安装 Go 工具

安装 `protoc` 的 Go 插件：

```shell
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

## 2. 获取代码

克隆项目到你的本地工作区：

```shell
git clone <your-repository-url>
cd game-layout
```

## 3. 定义或修改 API

所有的客户端-服务器以及服务器间的 API 都通过 Protocol Buffers 定义。

1.  **编辑 Proto 文件**:

    - 找到或创建位于 `api/proto/v1/` 目录下的 `.proto` 文件。
    - 例如，要添加一个新的玩家操作，你可能会修改 `hall.proto`（如果存在）或添加一个新的 `player.proto`。
    - **重要**: 每个消息都需要在 `msgid.proto` 中分配一个唯一的 `MsgId`。

2.  **生成 Go 代码**:
    - 修改完 `.proto` 文件后，运行根目录下的 `gen.bat` 脚本。
    - `.\gen.bat`
    - 该脚本会自动将 `.proto` 文件编译成 Go 代码，并存放在 `pkg/protocol/v1/` 目录下。

## 4. 实现业务逻辑

根据你的需求，在相应的服务中添加或修改代码。

- **大厅服务 (`hall`)**:

  - 业务逻辑实现在 `internal/hall/hall.go` 中。
  - 你可以在这里添加处理新 API 的方法。服务方法通常会接收 `context.Context` 和一个请求参数，并返回一个响应或错误。

- **网关服务 (`gateway`)**:

  - 通常情况下，你不需要修改网关的核心逻辑。
  - 如果需要添加新的中间件（如日志、认证、限流），可以在 `pkg/gateway/middleware/` 目录下创建。

- **共享模块 (`pkg`)**:
  - 如果你的功能是跨多个服务共享的，应在 `pkg/` 目录下创建或修改相应的模块。

## 5. 配置服务

- 服务的所有配置项都在 `config/` 目录下的 `app.toml` 文件中定义。
- 为了适应不同环境，项目使用了 `app.dev.toml` (开发) 和 `app.prod.toml` (生产) 进行覆盖。
- 在启动服务时，可以通过 `--config` 参数指定配置文件。

## 6. 本地运行和测试

你需要分别启动项目中的每个微服务。

- **启动 Etcd**: 确保你的服务发现依赖（如 Etcd）正在运行。

- **启动大厅服务**:

  ```shell
  go run ./cmd/hall/main.go --config=config/app.dev.toml
  ```

- **启动网关服务**:
  ```shell
  go run ./cmd/gateway/main.go --config=config/app.dev.toml
  ```

现在，网关应该正在监听客户端连接，并将业务请求路由到大厅服务。

## 7. 构建和部署

- **构建二进制文件**:
  ```shell
  go build -o ./bin/gateway ./cmd/gateway/main.go
  go build -o ./bin/hall ./cmd/hall/main.go
  ```
- **部署**: 将生成的二进制文件和配置文件 (`config/`) 部署到你的服务器上。确保生产环境使用 `app.prod.toml`。

---

_该文档由 AI 自动生成。_
