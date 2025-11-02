# 模块文档: 配置 (Configuration)

`game-layout` 项目使用 `spf13/viper` 库来管理配置，支持从 TOML 文件中加载配置信息。这种方式使得配置与代码分离，并且易于在不同环境（如开发、测试、生产）之间切换。

## 配置文件结构

- **`config/app.toml`**:

  - 这是基础配置文件，定义了所有可能的配置项及其默认值。
  - 它应该被纳入版本控制，作为配置结构的“蓝图”。

- **`config/app.dev.toml`**:

  - 开发环境的配置文件。
  - 只包含需要覆盖 `app.toml` 中默认值的配置项。例如，数据库地址、日志级别等。
  - 此文件通常不应提交到版本控制中，或者根据团队策略决定。

- **`config/app.prod.toml`**:
  - 生产环境的配置文件。
  - 包含生产环境的特定配置。

## 核心配置模块

- **`pkg/config/config.go`**:
  - 定义了与 `app.toml` 文件结构相对应的 Go 结构体 (`Config`)。
  - 提供了 `MustInit()` 函数，用于加载和解析配置文件。
  - 提供了 `Get()` 函数，用于在代码中获取全局配置实例。

### `Config` 结构体

`Config` 结构体是所有配置的载体，其字段和 `app.toml` 中的顶级键一一对应。

**示例 (`pkg/config/config.go`)**:

```go
package config

// ...

type AppConfig struct {
    Env   string `mapstructure:"env"`
    Debug bool   `mapstructure:"debug"`
}

type TCPConfig struct {
    Enabled     bool          `mapstructure:"enabled"`
    ListenAddr  string        `mapstructure:"listen_addr"`
    ReadDeadline time.Duration `mapstructure:"read_deadline"`
    // ...
}

type Config struct {
    App AppConfig `mapstructure:"app"`
    TCP TCPConfig `mapstructure:"tcp"`
    WS  WSConfig  `mapstructure:"ws"`
    // ... 其他配置
}

var globalConfig = &Config{}

// ...
```

`mapstructure` 标签用于告诉 `viper` 如何将 TOML 文件中的键映射到 Go 结构体的字段。

## 加载流程

1.  **启动时加载**:

    - 在每个服务的 `main` 函数中，程序首先调用 `config.MustInit()`。
    - `MustInit()` 接收一个配置文件路径作为参数（例如 `config/app.dev.toml`）。

2.  **Viper 的工作方式**:
    - `viper` 首先读取基础配置文件 `app.toml` 来获取所有默认值。
    - 然后，它会读取通过命令行参数指定的配置文件（如 `app.dev.toml`），并用其中的值覆盖已加载的默认值。
    - 最后，`viper.Unmarshal(globalConfig)` 将最终的配置值填充到 `globalConfig` 这个全局变量中。

## 如何在代码中使用配置

在项目的任何地方，你都可以通过调用 `config.Get()` 来获取已加载的配置。

```go
import "game-layout/pkg/config"

func SomeFunction() {
    cfg := config.Get()

    if cfg.App.Debug {
        // 做一些只在调试模式下执行的操作
    }

    serverAddr := cfg.TCP.ListenAddr
    // ...
}
```

## 如何添加新的配置项

1.  **在 `app.toml` 中添加**:
    在 `config/app.toml` 中添加新的配置节或键，并提供一个合理的默认值。

    ```toml
    # config/app.toml

    [new_module]
    enabled = true
    api_key = "default_key"
    timeout = "5s"
    ```

2.  **在 `config.go` 中更新结构体**:
    在 `pkg/config/config.go` 中，为新的配置项创建对应的 Go structure，并将其添加到顶层的 `Config` 结构体中。

    ```go
    // pkg/config/config.go

    type NewModuleConfig struct {
        Enabled bool          `mapstructure:"enabled"`
        ApiKey  string        `mapstructure:"api_key"`
        Timeout time.Duration `mapstructure:"timeout"`
    }

    type Config struct {
        // ... 其他配置
        NewModule NewModuleConfig `mapstructure:"new_module"`
    }
    ```

3.  **（可选）在环境配置中覆盖**:
    如果需要，可以在 `config/app.dev.toml` 或 `config/app.prod.toml` 中为新配置项提供特定环境的值。

    ```toml
    # config/app.dev.toml
    [new_module]
    api_key = "developer_secret_key"
    ```

完成以上步骤后，你就可以在代码中通过 `config.Get().NewModule` 来访问新的配置了。

---

_该文档由 AI 自动生成。_
