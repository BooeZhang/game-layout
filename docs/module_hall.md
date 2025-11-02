# 模块文档: 大厅 (Hall)

大厅服务 (`HallService`) 是一个示例性的业务逻辑服务，用于演示如何构建一个后端微服务并与网关集成。在实际项目中，你可以将其作为模板，开发其他业务服务，如战斗服务、聊天服务等。

## 主要职责

1.  **实现业务逻辑**:

    - 处理具体的业务请求，例如玩家登录、进入大厅、获取信息等。
    - 每个业务功能都作为一个导出的方法（Exported Method）在 `internal/hall/hall.go` 中实现。

2.  **RPC 服务**:

    - 大厅服务通过 RPC (Remote Procedure Call) 将其业务能力暴露给其他服务（主要是网关）。
    - 它使用 `smallnest/rpcx` 库来注册和启动一个 RPC 服务器。
    - 服务启动后，会向 Etcd 等服务注册中心注册自己的地址，以便网关能够发现它。

3.  **数据交互**:
    - 与数据库或缓存进行交互，以持久化或检索玩家数据。
    - 在 `game-layout` 中，数据存储的逻辑被抽象在 `pkg/store/` 和 `pkg/cache/` 模块中。大厅服务会调用这些模块来操作数据。

## 核心文件

- **`cmd/hall/main.go`**:

  - 服务的入口文件。
  - 负责初始化配置、日志，并创建和启动 `HallService` 实例。

- **`internal/hall/hall.go`**:
  - 大厅服务的核心实现。
  - `HallService` 结构体定义了服务的依赖（如配置、数据库连接等）。
  - 所有业务处理方法都在这里定义。

## 如何添加新的业务逻辑

假设我们要实现之前在 API 文档中定义的“获取背包信息”功能。

1.  **确保 API 代码已生成**:

    - 运行 `.\gen.bat` 脚本，确保 `GetBagInfoReq` 和 `GetBagInfoRes` 的 Go 代码已在 `pkg/protocol/v1/` 中生成。

2.  **在 `hall.go` 中添加方法**:

    - 打开 `internal/hall/hall.go` 文件。
    - 为 `HallService` 添加一个新方法 `GetBagInfo`。该方法必须是导出的（首字母大写）。
    - 方法签名遵循 `rpcx` 的规范：`func(ctx context.Context, args *ArgsType, reply *ReplyType) error`。

    ```go
    // internal/hall/hall.go

    package hall

    import (
        "context"
        "game-layout/pkg/protocol/v1" // 导入协议包
        // ... 其他导入
    )

    // ... HallService 结构体定义 ...

    // GetBagInfo 处理获取背包信息的请求
    func (s *HallService) GetBagInfo(ctx context.Context, args *v1.GetBagInfoReq, reply *v1.GetBagInfoRes) error {
        // 1. 从上下文中获取玩家 UID
        //    (这部分逻辑需要根据你的 RPC 调用约定来实现，通常通过 context 传递)
        //    uid, ok := ctx.Value("uid").(int64)
        //    if !ok {
        //        // 处理错误
        //    }

        // 2. 从数据库或缓存中查询玩家的背包数据
        //    items, err := s.store.GetPlayerBag(uid)
        //    if err != nil {
        //        // 处理错误
        //    }

        // 3. 填充响应数据
        //    reply.Items = items // 假设 items 是正确的类型

        log.Info().Msg("处理获取背包信息请求")
        // 示例：返回一个固定的物品列表
        reply.Items = []*v1.Item{
            {ItemId: 1001, Count: 10},
            {ItemId: 1002, Count: 5},
        }

        return nil
    }

    // ... 其他方法 ...
    ```

3.  **配置路由 (网关)**:

    - 网关需要知道哪个 `MsgId` 应该由 `HallService` 的哪个方法处理。
    - 这个映射关系通常在网关的路由模块中配置。在 `game-layout` 中，这可能是通过服务发现和约定来自动处理的。例如，`rpcx` 允许服务方法名与请求类型名相关联。
    - 在 `pkg/gateway/router/router.go` 中，确保有逻辑能将 `MsgId_GetBagInfoReq` 路由到 `HallService`。

4.  **重启服务**:
    - 重启大厅服务以加载新的业务逻辑。
    - `go run ./cmd/hall/main.go --config=config/app.dev.toml`

现在，当客户端发送 `GetBagInfoReq` 消息时，网关会通过 RPC 调用大厅服务的 `GetBagInfo` 方法，并将结果返回给客户端。

---

_该文档由 AI 自动生成。_
