# Conflow 配置中心 SDK API 文档

## 概述

Conflow 是一个轻量级的配置中心 SDK，供第三方应用程序集成使用。应用程序通过 Conflow SDK 连接到 LinkEdge 服务器，实现配置的订阅、接收和管理。

## 安装

```bash
go get github.com/conflow/sdk-go@latest
```

## 快速开始

```go
package main

import (
    "context"
    "log"
    "github.com/conflow/sdk-go/sdk"
)

func main() {
    // 创建客户端
    client, _ := sdk.NewClient(&sdk.ClientConfig{
        ServerAddr: "linkedge-server:9090",
    })
    defer client.Close()

    // 连接
    client.Connect(context.Background())

    // 订阅配置
    client.Subscribe(context.Background(), &sdk.SubscribeRequest{
        Namespace: "production",
        Group:     "app-group",
        DataIDs:   []string{"app.yaml"},
        OnChange: func(event *sdk.ConfigChangeEvent) {
            log.Printf("Config changed: %s", event.DataID)
        },
    })
}
```

## API 参考

### ClientConfig 客户端配置

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| ServerAddr | string | "localhost:9090" | LinkEdge 服务器地址 |
| DeviceID | string | 自动生成 | 设备唯一标识 |
| Labels | map[string]string | nil | 设备标签 |
| GroupID | string | "default-config-center" | 目标分组 ID |
| DefaultNamespace | string | "default" | 默认命名空间 |
| DefaultGroup | string | "DEFAULT_GROUP" | 默认分组 |
| EnableCache | bool | true | 启用本地缓存 |
| CacheDir | string | "/tmp/conflow/cache" | 缓存目录 |
| EnableFileSave | bool | false | 启用文件保存 |
| FileDir | string | "" | 文件保存目录 |
| EnableAutoReconnect | bool | true | 启用自动重连 |
| ReconnectInterval | time.Duration | 5s | 重连间隔 |
| MaxRetries | int | 10 | 最大重试次数 |
| Logger | Logger | DefaultLogger | 日志实现 |
| LogLevel | string | "info" | 日志级别 |

### Client 接口

#### Connect

连接到 LinkEdge 服务器。

```go
func (c *Client) Connect(ctx context.Context) error
```

**参数:**
- `ctx context.Context` - 上下文

**返回:**
- `error` - 错误信息

---

#### Close

关闭客户端连接。

```go
func (c *Client) Close() error
```

**返回:**
- `error` - 错误信息

---

#### Subscribe

订阅配置变更。

```go
func (c *Client) Subscribe(ctx context.Context, req *SubscribeRequest) (*Subscription, error)
```

**参数:**
- `ctx context.Context` - 上下文
- `req *SubscribeRequest` - 订阅请求

**返回:**
- `*Subscription` - 订阅对象
- `error` - 错误信息

---

#### Unsubscribe

取消订阅。

```go
func (c *Client) Unsubscribe(subscriptionID string) error
```

**参数:**
- `subscriptionID string` - 订阅 ID

**返回:**
- `error` - 错误信息

---

#### GetConfig

获取单个配置。

```go
func (c *Client) GetConfig(ctx context.Context, namespace, group, dataID string) (*Config, error)
```

**参数:**
- `ctx context.Context` - 上下文
- `namespace string` - 命名空间
- `group string` - 分组
- `dataID string` - 配置 ID

**返回:**
- `*Config` - 配置对象
- `error` - 错误信息

---

#### GetAllConfigs

获取所有配置。

```go
func (c *Client) GetAllConfigs(ctx context.Context) ([]*Config, error)
```

**返回:**
- `[]*Config` - 配置列表
- `error` - 错误信息

---

#### Listen

注册配置监听器。

```go
func (c *Client) Listen(listener ConfigListener) error
```

**参数:**
- `listener ConfigListener` - 监听器

**返回:**
- `error` - 错误信息

---

#### Unlisten

取消监听器。

```go
func (c *Client) Unlisten(listener ConfigListener) error
```

---

#### GetStats

获取客户端统计信息。

```go
func (c *Client) GetStats() *ClientStats
```

**返回:**
- `*ClientStats` - 统计信息

---

### SubscribeRequest 订阅请求

| 字段 | 类型 | 必填 | 描述 |
|------|------|------|------|
| Namespace | string | 是 | 命名空间 |
| Group | string | 是 | 分组 |
| DataIDs | []string | 是 | 订阅的配置 ID 列表 |
| OnChange | OnChangeFunc | 是 | 变更回调函数 |
| EnableCache | bool | 否 | 启用本地缓存 |
| SubscribeAll | bool | 否 | 订阅所有配置 |
| SaveToFile | bool | 否 | 保存到文件 |
| FileDir | string | 否 | 文件保存目录 |

### Config 配置对象

| 字段 | 类型 | 描述 |
|------|------|------|
| Namespace | string | 命名空间 |
| Group | string | 分组 |
| DataID | string | 配置 ID |
| Content | string | 配置内容 |
| ContentType | string | 内容类型 |
| Version | int64 | 版本号 |
| MD5 | string | MD5 校验和 |
| UpdatedAt | time.Time | 更新时间 |
| Tags | []string | 标签 |
| Metadata | map[string]string | 扩展元数据 |

### ConfigChangeEvent 配置变更事件

| 字段 | 类型 | 描述 |
|------|------|------|
| Namespace | string | 命名空间 |
| Group | string | 分组 |
| DataID | string | 配置 ID |
| Content | string | 配置内容 |
| ContentType | string | 内容类型 |
| Version | int64 | 版本号 |
| MD5 | string | MD5 校验和 |
| Timestamp | time.Time | 时间戳 |
| Type | ChangeType | 变更类型 |
| Tags | []string | 标签 |
| Metadata | map[string]string | 扩展元数据 |

### ChangeType 变更类型

| 值 | 描述 |
|-----|------|
| `ChangeCreate` | 新建配置 |
| `ChangeUpdate` | 更新配置 |
| `ChangeDelete` | 删除配置 |

### ConfigListener 配置监听器接口

```go
type ConfigListener interface {
    OnConfigChange(event *ConfigChangeEvent)
}
```

---

## 高级用法

### 1. 实现配置热加载

```go
type HotReloadListener struct {
    reloadFunc func(dataID, content string)
}

func (l *HotReloadListener) OnConfigChange(event *sdk.ConfigChangeEvent) {
    if event.Type == sdk.ChangeUpdate {
        l.reloadFunc(event.DataID, event.Content)
    }
}

// 使用
listener := &HotReloadListener{
    reloadFunc: reloadAppConfig,
}
client.Listen(listener)
```

### 2. 配置持久化到文件

```go
client.Subscribe(ctx, &sdk.SubscribeRequest{
    Namespace: "production",
    Group:     "app-group",
    DataIDs:   []string{"app.yaml"},
    SaveToFile: true,
    FileDir:    "/etc/myapp/config",
    OnChange: func(event *sdk.ConfigChangeEvent) {
        // 配置已自动保存到文件
        notifyConfigChanged(event.DataID)
    },
})
```

### 3. 使用本地缓存

```go
client, _ := sdk.NewClient(&sdk.ClientConfig{
    ServerAddr:  "localhost:9090",
    EnableCache: true,
    CacheDir:    "/var/cache/myapp/conflow",
})

// 应用启动时从缓存加载配置
config, _ := client.GetConfig(ctx, "prod", "app", "config.yaml")
if config != nil {
    loadConfig(config.Content)
}
```

### 4. 自定义日志

```go
type MyLogger struct{}

func (l *MyLogger) Infof(format string, args ...interface{}) {
    log.Printf("[MYAPP] "+format, args...)
}

func (l *MyLogger) Errorf(format string, args ...interface{}) {
    log.Printf("[MYAPP ERROR] "+format, args...)
}

func (l *MyLogger) Warnf(format string, args ...interface{}) {
    log.Printf("[MYAPP WARN] "+format, args...)
}

func (l *MyLogger) Debugf(format string, args ...interface{}) {
    log.Printf("[MYAPP DEBUG] "+format, args...)
}

client, _ := sdk.NewClient(&sdk.ClientConfig{
    ServerAddr: "localhost:9090",
    Logger:     &MyLogger{},
})
```

---

## 错误处理

| 错误 | 描述 | 处理建议 |
|------|------|----------|
| `ErrInvalidServerAddr` | 无效的服务器地址 | 检查 ServerAddr 格式 |
| `ErrNotConnected` | 未连接到服务器 | 调用 Connect() |
| `ErrConfigNotFound` | 配置未找到 | 检查订阅配置 |
| `ErrSubscriptionNotFound` | 订阅不存在 | 检查订阅 ID |

---

## 最佳实践

1. **应用启动时**：
   - 先创建并连接客户端
   - 注册配置监听器
   - 订阅配置
   - 从缓存加载初始配置

2. **运行时**：
   - 通过 OnChange 回调处理配置变更
   - 使用本地缓存减少网络请求

3. **关闭时**：
   - 取消所有订阅
   - 关闭客户端连接

4. **生产环境**：
   - 启用本地缓存
   - 启用文件持久化
   - 设置合理的超时时间
   - 实现日志和监控
