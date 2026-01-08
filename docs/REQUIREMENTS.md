# Conflow 配置中心 SDK 设计文档

## 1. 项目概述

### 1.1 项目定位
`conflow` 是一个独立的配置中心 SDK 供第三方应用程序集成使用。应用程序通过 conflow SDK 连接到 LinkEdge 服务器，接收配置文件的下发和更新。

### 1.2 与 LinkEdge 的关系

```
┌─────────────────────────────────────────────────────────────────┐
│                    LinkEdge Server                              │
│  ┌───────────────┐  ┌──────────────┐  ┌──────────────────┐   │
│  │ Normal Group  │  │ ConfigCenter │  │  Config Delivery │   │
│  │   (全功能)     │  │    Group     │  │     Service      │   │
│  └───────────────┘  └──────────────┘  └──────────────────┘   │
└─────────────────────────────────────────────────────────────────┘
           │                            │
           │ gRPC                       │ gRPC (配置推送)
           ▼                            ▼
┌─────────────────────┐    ┌──────────────────────────────────┐
│  LinkEdge Agent     │    │   第三方应用 (使用 Conflow SDK)   │
│  (完整功能)         │    │  ┌─────────────────────────────┐ │
│                     │    │  │   Conflow SDK               │ │
│  - 远程命令         │    │  │   - 配置订阅               │ │
│  - 状态上报         │    │  │   - 配置监听               │ │
│  - 文件传输         │    │  │   - 自动重连               │ │
│  - 配置接收         │    │  │   - 本地缓存               │ │
└─────────────────────┘    │  └─────────────────────────────┘ │
                           │                                   │
                           └───────────────────────────────────�
```

### 1.3 对比：LinkEdge Agent vs Conflow SDK

| 特性 | LinkEdge Agent | Conflow SDK |
|------|---------------|-------------|
| 部署方式 | 独立进程 | 嵌入应用 |
| 功能范围 | 完整（命令、状态、文件、配置） | 仅配置订阅 |
| 权限 | NORMAL 分组 | CONFIG_CENTER 分组 |
| 通信方式 | gRPC 双向流 | gRPC 配置订阅 |
| 使用场景 | 边缘设备管理 | 应用配置管理 |

## 2. 参考设计：Nacos SDK

### 2.1 Nacos Go SDK 核心接口

```go
// Nacos 客户端核心接口
type NacosClient interface {
    // 配置管理
    PublishConfig(param vo.ConfigParam) (bool, error)
    GetConfig(param vo.ConfigParam) (string, error)
    DeleteConfig(param vo.ConfigParam) (bool, error)
    ListenConfig(params vo.ConfigParam) (err error)

    // 服务发现（conflow 不需要）
    // ...
}

// 配置监听器
type ConfigListener interface {
    OnConfigChanged(event ConfigChangeEvent)
}

// 配置变更事件
type ConfigChangeEvent struct {
    Namespace string
    Group     string
    DataID    string
    Content   string
}
```

### 2.2 Nacos 使用示例

```go
// 创建客户端
client := nacos.NewNacosClient(...)

// 配置监听
err := client.ListenConfig(vo.ConfigParam{
    DataId: "app.yaml",
    Group:   "DEFAULT_GROUP",
    OnChange: func(namespace, group, dataId, data string) {
        // 处理配置变更
        saveConfigToFile(dataId, data)
    },
})

// 获取当前配置
content, err := client.GetConfig(vo.ConfigParam{
    DataId: "app.yaml",
    Group:  "DEFAULT_GROUP",
})
```

## 3. Conflow SDK 设计

### 3.1 核心接口

```go
// Conflow 客户端接口
type Client interface {
    // 连接管理
    Connect(ctx context.Context) error
    Close() error

    // 配置订阅
    Subscribe(ctx context.Context, req *SubscribeRequest) (*Subscription, error)
    Unsubscribe(subscriptionID string) error

    // 配置获取
    GetConfig(ctx context.Context, namespace, group, dataID string) (*Config, error)
    GetAllConfigs(ctx context.Context) ([]*Config, error)

    // 配置监听
    Listen(listener ConfigListener) error
    Unlisten(listener ConfigListener) error
}

// 配置订阅请求
type SubscribeRequest struct {
    // 标识信息
    Namespace   string   // 命名空间
    Group       string   // 分组
    DataIDs     []string // 订阅的配置ID列表（"*" 表示订阅所有）

    // 回调处理
    OnChange    OnChangeFunc

    // 本地存储
    EnableCache bool              // 启用本地缓存
    CacheDir    string            // 缓存目录
    SaveToFile  bool              // 保存到文件
    FileDir     string            // 文件保存目录
}

// 配置变更回调
type OnChangeFunc func(event *ConfigChangeEvent)

// 配置变更事件
type ConfigChangeEvent struct {
    Namespace string
    Group     string
    DataID    string
    Content   string
    ContentType string
    Version   string
    MD5       string
    Timestamp time.Time
    Type      ChangeType // CREATE, UPDATE, DELETE
}

// 配置监听器接口
type ConfigListener interface {
    OnConfigChange(event *ConfigChangeEvent)
}

// 订阅对象
type Subscription struct {
    ID         string
    Namespace  string
    Group      string
    DataIDs    []string
    OnChange   OnChangeFunc
    cancelFunc context.CancelFunc
}

// 配置对象
type Config struct {
    Namespace   string
    Group       string
    DataID      string
    Content     string
    ContentType string
    Version     int64
    MD5         string
    Tags        []string
}
```

### 3.2 客户端配置

```go
// ClientConfig 客户端配置
type ClientConfig struct {
    // 服务器连接
    ServerAddr    string   // 服务器地址 (host:port)
    Timeout       time.Duration

    // 设备标识
    DeviceID      string   // 设备ID（可选，自动生成）
    Labels        map[string]string  // 设备标签
    GroupID       string   // 目标分组ID（可选，默认使用配置中心分组）

    // 订阅配置
    DefaultNamespace string  // 默认命名空间
    DefaultGroup     string  // 默认分组

    // 本地缓存
    EnableCache    bool
    CacheDir       string

    // 重连配置
    EnableAutoReconnect bool
    ReconnectInterval   time.Duration
    MaxRetries          int

    // 日志
    Logger        Logger
    LogLevel      string
}

// Logger 接口
type Logger interface {
    Debugf(format string, args ...interface{})
    Infof(format string, args ...interface{})
    Warnf(format string, args ...interface{})
    Errorf(format string, args ...interface{})
}
```

### 3.3 使用示例

```go
import "github.com/conflow/sdk-go"

func main() {
    // 创建客户端
    client, err := conflow.NewClient(&conflow.ClientConfig{
        ServerAddr:    "linkedge-server:9090",
        DeviceID:      "app-prod-01",
        EnableCache:   true,
        CacheDir:      "/var/cache/conflow",
    })
    if err != nil {
        log.Fatal(err)
    }
    defer client.Close()

    // 连接服务器
    ctx := context.Background()
    if err := client.Connect(ctx); err != nil {
        log.Fatal(err)
    }

    // 订阅配置
    sub, err := client.Subscribe(ctx, &conflow.SubscribeRequest{
        Namespace: "production",
        Group:     "app-group",
        DataIDs:   []string{"app.yaml", "database.yaml"},
        SaveToFile: true,
        FileDir:    "/etc/myapp/config",
        OnChange: func(event *conflow.ConfigChangeEvent) {
            log.Printf("Config changed: %s/%s", event.DataID, event.Version)
            if event.Type == conflow.ChangeUpdate {
                // 重新加载应用配置
                reloadApplicationConfig(event.DataID, event.Content)
            }
        },
    })
    if err != nil {
        log.Fatal(err)
    }
    defer sub.Unsubscribe()

    // 获取当前配置
    config, err := client.GetConfig(ctx, "production", "app-group", "app.yaml")
    if err != nil {
        log.Fatal(err)
    }

    // 应用启动
    runApplication(config.Content)

    // 等待退出
    select {}
}
```

## 4. gRPC 协议

### 4.1 服务定义

```protobuf
// 配置订阅服务
service ConfigService {
    // 双流配置订阅
    rpc Subscribe(stream SubscribeRequest) returns (stream ConfigPush);

    // 配置确认
    rpc Ack(ConfigAck) returns (ConfigAckResponse);
}

// 订阅请求
message SubscribeRequest {
    string device_id = 1;      // 设备ID
    string namespace = 2;      // 命名空间
    string group = 3;          // 分组
    repeated string data_ids = 4; // 订阅的配置ID列表
    map<string, string> labels = 5; // 设备标签
}

// 配置推送
message ConfigPush {
    string namespace = 1;      // 命名空间
    string group = 2;          // 分组
    string data_id = 3;        // 配置ID
    string content = 4;        // 配置内容
    string content_type = 5;   // 内容类型
    int64 version = 6;         // 版本号
    string md5 = 7;            // MD5
    ChangeType change_type = 8; // 变更类型
    int64 timestamp = 9;       // 时间戳
}

// 配置确认
message ConfigAck {
    string device_id = 1;
    string namespace = 2;
    string group = 3;
    string data_id = 4;
    int64 version = 5;
    string md5 = 6;
    bool success = 7;
    string error = 8;
}

enum ChangeType {
    CREATE = 0;
    UPDATE = 1;
    DELETE = 2;
}
```

### 4.2 连接流程

```
客户端                            服务器
  │                                │
  │──── SubscribeRequest ────────>│
  │   (device_id, namespace,       │
  │    group, data_ids)            │
  │                                │
  │<──── 当前配置推送 ───────────│
  │   (所有订阅的配置)              │
  │                                │
  │──── ConfigAck ──────────────>│
  │                                │
  │<──── ConfigPush (变更) ───────│
  │   (增量推送)                   │
  │                                │
  │──── ConfigAck ──────────────>│
  │                                │
  │<──── 心跳检测 ────────────────│
  │                                │
```

## 5. 项目结构

```
conflow/
├── sdk/                    # Go SDK
│   ├── client.go          # 客户端实现
│   ├── config.go          # 配置模型
│   ├── subscription.go    # 订阅管理
│   ├── cache.go           # 本地缓存
│   ├── reconn.go          # 重连机制
│   └── logger.go          # 日志接口
├── proto/                 # Proto 文件
│   └── config.proto       # 配置服务定义
├── examples/              # 示例代码
│   └── simple/
│       └── main.go
├── docs/                  # 文档
│   ├── README.md
│   ├── API.md
│   └── INTEGRATION.md
├── go.mod
└── go.sum
```

## 6. 功能列表

### Phase 1: 基础功能 (MVP)
- [x] gRPC 客户端连接
- [ ] 配置订阅
- [ ] 配置变更推送接收
- [ ] 自动重连
- [ ] 基础日志

### Phase 2: 增强功能
- [ ] 本地缓存
- [ ] 配置文件写入
- [ ] 配置校验 (MD5)
- [ ] 版本管理
- [ ] 多订阅管理

### Phase 3: 高级功能
- [ ] 配置加密
- [ ] 配置灰度发布
- [ ] 配置回滚
- [ ] 监控指标
- [ ] 分布式锁

## 7. 与 LinkEdge Server 集成

### 7.1 设备注册

```go
// Conflow SDK 连接时自动注册到 ConfigCenter 分组
registerReq := &v1.DeviceRegisterRequest{
    DeviceId: deviceID,
    Labels:   labels,
    GroupId:  "default-config-center",  // 或用户指定
}
```

### 7.2 权限限制

Conflow SDK 连接的设备：
- 只能进行配置订阅和接收
- 不能执行远程命令
- 不能上报设备状态
- 不能进行文件传输

## 8. 版本和发布

### 8.1 模块名
```
github.com/conflow/sdk-go
```

### 8.2 版本策略
- 遵循语义化版本 (Semantic Versioning)
- 主版本: v1.0.0
- 与 LinkEdge Server 保持兼容

### 8.3 发布
- Go Module: `go get github.com/conflow/sdk-go@latest`
- Docker: (可选)
