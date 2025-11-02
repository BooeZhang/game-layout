# API 文档与定义

在 `game-layout` 项目中，所有 API 都使用 Protocol Buffers (Protobuf) 进行定义。这种方式使得 API 结构清晰、类型安全，并且支持跨语言生成代码。

API 定义的源文件位于 `api/proto/v1/` 目录。

## 核心 API 文件

### 1. `msgid.proto`

这是最重要的协议文件之一，它定义了所有客户端与服务器之间通信的消息 ID（`MsgId`）。每个请求和推送都必须有一个唯一的 `MsgId`。

- **作用**:

  - 作为消息路由的唯一标识。网关根据 `MsgId` 将消息路由到正确的后端服务。
  - 客户端和服务器通过 `MsgId` 来识别和处理不同的消息。

- **开发规范**:
  - 当你添加一个新的 API 请求或推送时，必须在此文件中为其分配一个新的、唯一的 `MsgId`。
  - 建议按模块对 `MsgId`进行分组，并添加注释，方便管理。

**示例**:

```protobuf
// api/proto/v1/msgid.proto

enum MsgId {
  None = 0;

  // ================= 认证/登录 =================
  LoginReq = 101;
  LoginRes = 102;

  // ================= 大厅 =================
  EnterHallReq = 201;
  EnterHallRes = 202;

  // ================= 推送 =================
  KickNotify = 901; // 踢出玩家通知
}
```

### 2. `common.proto`

该文件定义了在多个 API 之间共享的通用数据结构。

- **作用**: 提高代码复用性，避免重复定义相同的数据结构。
- **示例**:
  - `PlayerInfo`: 玩家基本信息。
  - `ErrorInfo`: 通用错误信息结构。

**示例**:

```protobuf
// api/proto/v1/common.proto

message PlayerInfo {
  int64 id = 1;
  string nickname = 2;
  int32 level = 3;
}

message ErrorInfo {
  int32 code = 1;
  string message = 2;
}
```

### 3. `notify.proto`

此文件专门用于定义服务器主动向客户端推送的消息（通知）。

- **作用**: 将服务器推送和客户端请求-响应模式清晰地分离开。
- **开发规范**:
  - 所有不需要客户端请求即可触发的服务器消息都应在此定义。
  - 对应的 `MsgId` 必须在 `msgid.proto` 中定义。

**示例**:

```protobuf
// api/proto/v1/notify.proto

import "api/proto/v1/msgid.proto";

// 踢出通知
message KickNotify {
  option (msgid) = KickNotify;
  string reason = 1; // 踢出原因
}
```

## 如何添加一个新的 API

假设你需要添加一个“获取玩家背包信息”的 API。

1. **分配 `MsgId`**:
   在 `api/proto/v1/msgid.proto` 中添加 `GetBagInfoReq` 和 `GetBagInfoRes`。

   ```protobuf
   // api/proto/v1/msgid.proto
   enum MsgId {
     // ... 其他 MsgId
     GetBagInfoReq = 301;
     GetBagInfoRes = 302;
   }
   ```

2. **定义请求和响应结构**:
   创建一个新的 `.proto` 文件，例如 `bag.proto`，或者在现有的相关文件（如 `hall.proto`）中添加。

   ```protobuf
   // api/proto/v1/bag.proto
   syntax = "proto3";
   package v1;
   option go_package = "game-layout/pkg/protocol/v1;v1";
   import "api/proto/v1/msgid.proto";
   import "api/proto/v1/common.proto"; // 假设物品信息是公共结构

   message GetBagInfoReq {
     option (msgid) = GetBagInfoReq;
     // 通常请求是空的，因为玩家信息在会话中
   }

   message Item {
     int32 item_id = 1;
     int32 count = 2;
   }

   message GetBagInfoRes {
     option (msgid) = GetBagInfoRes;
     repeated Item items = 1;
     ErrorInfo error = 2; // 包含错误信息
   }
   ```

3. **生成代码**:
   运行 `.\gen.bat` 脚本，新的 Go 代码将被生成在 `pkg/protocol/v1/` 目录下。

4. **实现业务逻辑**:
   在对应的服务（例如 `hall` 服务）中，添加处理 `GetBagInfoReq` 的方法。

**示例**:

```protobuf
// api/proto/v1/msgid.proto

enum MsgId {
  None = 0;

  // ================= 认证/登录 =================
  LoginReq = 101;
  LoginRes = 102;

  // ================= 大厅 =================
  EnterHallReq = 201;
  EnterHallRes = 202;

  // ================= 推送 =================
  KickNotify = 901; // 踢出玩家通知
}
```

### 2. `common.proto`

该文件定义了在多个 API 之间共享的通用数据结构。

- **作用**: 提高代码复用性，避免重复定义相同的数据结构。
- **示例**:
  - `PlayerInfo`: 玩家基本信息。
  - `ErrorInfo`: 通用错误信息结构。

**示例**:

```protobuf
// api/proto/v1/common.proto

message PlayerInfo {
  int64 id = 1;
  string nickname = 2;
  int32 level = 3;
}

message ErrorInfo {
  int32 code = 1;
  string message = 2;
}
```

### 3. `notify.proto`

此文件专门用于定义服务器主动向客户端推送的消息（通知）。

- **作用**: 将服务器推送和客户端请求-响应模式清晰地分离开。
- **开发规范**:
  - 所有不需要客户端请求即可触发的服务器消息都应在此定义。
  - 对应的 `MsgId` 必须在 `msgid.proto` 中定义。

**示例**:

```protobuf
// api/proto/v1/notify.proto

import "api/proto/v1/msgid.proto";

// 踢出通知
message KickNotify {
  option (msgid) = KickNotify;
  string reason = 1; // 踢出原因
}
```

## 如何添加一个新的 API

假设你需要添加一个“获取玩家背包信息”的 API。

1.  **分配 `MsgId`**:
    在 `api/proto/v1/msgid.proto` 中添加 `GetBagInfoReq` 和 `GetBagInfoRes`。

    ```protobuf
    // api/proto/v1/msgid.proto
    enum MsgId {
      // ... 其他 MsgId
      GetBagInfoReq = 301;
      GetBagInfoRes = 302;
    }
    ```

2.  **定义请求和响应结构**:
    创建一个新的 `.proto` 文件，例如 `bag.proto`，或者在现有的相关文件（如 `hall.proto`）中添加。

    ```protobuf
    // api/proto/v1/bag.proto
    syntax = "proto3";
    package v1;
    option go_package = "game-layout/pkg/protocol/v1;v1";
    import "api/proto/v1/msgid.proto";
    import "api/proto/v1/common.proto"; // 假设物品信息是公共结构

    message GetBagInfoReq {
      option (msgid) = GetBagInfoReq;
      // 通常请求是空的，因为玩家信息在会话中
    }

    message Item {
      int32 item_id = 1;
      int32 count = 2;
    }

    message GetBagInfoRes {
      option (msgid) = GetBagInfoRes;
      repeated Item items = 1;
      ErrorInfo error = 2; // 包含错误信息
    }
    ```

3.  **生成代码**:
    运行 `.\gen.bat` 脚本，新的 Go 代码将被生成在 `pkg/protocol/v1/` 目录下。

4.  **实现业务逻辑**:
    在对应的服务（例如 `hall` 服务）中，添加处理 `GetBagInfoReq` 的方法。

---

_该文档由 AI 自动生成。_
