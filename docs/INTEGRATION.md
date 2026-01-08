# Conflow SDK 集成指南

## 目录

1. [环境准备](#环境准备)
2. [集成步骤](#集成步骤)
3. [配置说明](#配置说明)
4. [常见问题](#常见问题)
5. [最佳实践](#最佳实践)

---

## 环境准备

### 1.1 LinkEdge Server

确保 LinkEdge Server 已运行并可访问：

```bash
# 检查 LinkEdge Server 状态
curl http://linkedge-server:8080/health
```

### 1.2 创建配置中心分组

在 LinkEdge Server 中创建配置中心分组：

```bash
curl -X POST http://linkedge-server:8080/api/v1/groups \
  -H "Content-Type: application/json" \
  -d '{
    "group_name": "config-center",
    "type": "CONFIG_CENTER",
    "description": "配置中心分组"
  }'
```

### 1.3 准备配置数据

在 LinkEdge Server 中添加配置：

```bash
curl -X POST http://linkedge-server:8080/api/v1/groups/config-center/configs \
  -H "Content-Type: application/json" \
  -d '{
    "file_name": "app.yaml",
    "file_path": "/etc/myapp/config.yaml",
    "content": "base64_encoded_content",
    "version": "v1.0.0"
  }'
```

---

## 集成步骤

### 2.1 添加依赖

在项目的 `go.mod` 中添加依赖：

```bash
go get github.com/conflow/sdk-go@latest
go mod tidy
```

### 2.2 初始化客户端

```go
package main

import (
    "context"
    "log"
    "os"

    "github.com/conflow/sdk-go/sdk"
)

var client *sdk.Client

func InitConfigCenter() error {
    // 从环境变量读取配置
    serverAddr := os.Getenv("CONFLOW_SERVER_ADDR")
    if serverAddr == "" {
        serverAddr = "localhost:9090"
    }

    deviceID := os.Getenv("DEVICE_ID")
    groupID := os.Getenv("CONFIG_GROUP_ID")

    // 创建客户端
    var err error
    client, err = sdk.NewClient(&sdk.ClientConfig{
        ServerAddr: serverAddr,
        DeviceID:   deviceID,
        GroupID:    groupID,
        Labels: map[string]string{
            "app":     getAppName(),
            "version": getAppVersion(),
            "env":     getEnvironment(),
        },
        EnableCache:    true,
        CacheDir:       "/var/cache/myapp/conflow",
        EnableFileSave: true,
        FileDir:        "/etc/myapp/config",
    })
    if err != nil {
        return err
    }

    // 连接服务器
    ctx := context.Background()
    if err := client.Connect(ctx); err != nil {
        return err
    }

    log.Println("Connected to Conflow server")
    return nil
}
```

### 2.3 订阅配置

```go
func SubscribeConfigs() error {
    ctx := context.Background()

    // 定义配置变更回调
    onConfigChange := func(event *sdk.ConfigChangeEvent) {
        log.Printf("[Conflow] Config changed: %s/%s (v%d)",
            event.Namespace, event.DataID, event.Version)

        switch event.Type {
        case sdk.ChangeCreate:
            handleConfigCreate(event)
        case sdk.ChangeUpdate:
            handleConfigUpdate(event)
        case sdk.ChangeDelete:
            handleConfigDelete(event)
        }
    }

    // 订阅配置
    sub, err := client.Subscribe(ctx, &sdk.SubscribeRequest{
        Namespace: getConfigNamespace(),
        Group:     getConfigGroup(),
        DataIDs:   getConfigDataIDs(),
        OnChange:  onConfigChange,
    })
    if err != nil {
        return err
    }

    log.Println("Subscribed to configs")
    return nil
}

func handleConfigUpdate(event *sdk.ConfigChangeEvent) {
    // 配置更新处理
    switch event.DataID {
    case "app.yaml":
        reloadAppConfig(event.Content)
    case "database.yaml":
        reloadDatabaseConfig(event.Content)
    }
}
```

### 2.4 加载初始配置

```go
func LoadInitialConfigs() error {
    ctx := context.Background()

    // 获取所有配置
    configs, err := client.GetAllConfigs(ctx)
    if err != nil {
        return err
    }

    // 应用配置
    for _, cfg := range configs {
        log.Printf("[Conflow] Loading config: %s", cfg.DataID)
        applyConfig(cfg)
    }

    return nil
}

func applyConfig(cfg *sdk.Config) {
    switch cfg.DataID {
    case "app.yaml":
        var appConfig AppConfig
        if err := yaml.Unmarshal([]byte(cfg.Content), &appConfig); err != nil {
            log.Printf("Failed to parse app config: %v", err)
            return
        }
        setAppConfig(appConfig)

    case "database.yaml":
        var dbConfig DatabaseConfig
        if err := yaml.Unmarshal([]byte(cfg.Content), &dbConfig); err != nil {
            log.Printf("Failed to parse db config: %v", err)
            return
        }
        setDatabaseConfig(dbConfig)
    }
}
```

### 2.5 优雅关闭

```go
func Cleanup() {
    if client != nil {
        log.Println("Closing Conflow client...")
        client.Close()
    }
}
```

---

## 配置说明

### 3.1 环境变量

| 变量名 | 说明 | 默认值 |
|--------|------|--------|
| `CONFLOW_SERVER_ADDR` | LinkEdge 服务器地址 | localhost:9090 |
| `DEVICE_ID` | 设备ID | 自动生成 |
| `CONFIG_GROUP_ID` | 配置分组ID | default-config-center |
| `CONFIG_NAMESPACE` | 配置命名空间 | default |
| `CONFIG_GROUP` | 配置分组 | DEFAULT_GROUP |

### 3.2 应用配置

```go
config := &sdk.ClientConfig{
    // 连接配置
    ServerAddr: "linkedge-server:9090",
    Timeout:    30 * time.Second,

    // 设备标识
    DeviceID: "my-app-prod-01",
    Labels: map[string]string{
        "app":      "myapp",
        "env":      "production",
        "version":  "1.0.0",
        "region":   "cn-north",
    },

    // 订阅配置
    DefaultNamespace: "production",
    DefaultGroup:    "app-group",

    // 缓存配置
    EnableCache:     true,
    CacheDir:        "/var/cache/myapp/conflow",

    // 文件保存
    EnableFileSave:  true,
    FileDir:         "/etc/myapp/config",

    // 重连配置
    EnableAutoReconnect: true,
    ReconnectInterval:   5 * time.Second,
    MaxRetries:          10,

    // 日志配置
    LogLevel:  "info",
}
```

---

## 常见问题

### Q1: 如何处理配置加载失败？

**A:** 实现降级策略，使用本地默认配置：

```go
func LoadConfigs() {
    // 先从 Conflow 加载
    if err := loadFromConflow(); err != nil {
        log.Printf("Failed to load from Conflow: %v", err)
        // 降级到本地配置
        log.Println("Loading local default config...")
        loadLocalConfig()
    }
}
```

### Q2: 如何实现配置的原子更新？

**A:** 使用临时文件 + 原子重命名：

```go
func saveConfigAtomically(path, content string) error {
    // 写入临时文件
    tmpPath := path + ".tmp"
    if err := os.WriteFile(tmpPath, []byte(content), 0644); err != nil {
        return err
    }

    // 原子重命名
    return os.Rename(tmpPath, path)
}
```

### Q3: 如何处理配置格式错误？

**A:** 在回调中添加验证逻辑：

```go
func OnConfigChange(event *sdk.ConfigChangeEvent) {
    // 验证配置格式
    if err := validateConfig(event); err != nil {
        log.Printf("Invalid config: %v", err)
        return
    }

    // 验证通过后才应用
    applyConfig(event)
}

func validateConfig(event *sdk.ConfigChangeEvent) error {
    switch event.ContentType {
    case "yaml":
        var iface interface{}
        return yaml.Unmarshal([]byte(event.Content), &iface)
    case "json":
        var iface interface{}
        return json.Unmarshal([]byte(event.Content), &iface)
    default:
        return fmt.Errorf("unknown content type: %s", event.ContentType)
    }
}
```

### Q4: 如何处理网络中断？

**A:** SDK 内置自动重连机制，同时使用本地缓存：

```go
config := &sdk.ClientConfig{
    EnableAutoReconnect: true,
    ReconnectInterval:   5 * time.Second,
    EnableCache:        true,
    CacheDir:           "/var/cache/myapp/conflow",
}
```

---

## 最佳实践

### 5.1 配置组织

推荐的三层配置结构：

```
production/          # 命名空间（环境）
├── common/          # 通用配置
│   ├── logging.yaml
│   └── tracing.yaml
├── database/        # 数据库配置
│   ├── mysql.yaml
│   └── redis.yaml
└── app/             # 应用配置
    ├── config.yaml
    └── features.yaml
```

### 5.2 配置监听器

实现多个配置监听器，各自处理不同类型的配置：

```go
// 数据库配置监听器
type DatabaseConfigListener struct{}

func (l *DatabaseConfigListener) OnConfigChange(event *sdk.ConfigChangeEvent) {
    if strings.HasPrefix(event.DataID, "database") {
        reconnectDatabase(event.Content)
    }
}

// 功能开关监听器
type FeatureToggleListener struct{}

func (l *FeatureToggleListener) OnConfigChange(event *sdk.ConfigChangeEvent) {
    if strings.HasPrefix(event.DataID, "features") {
        updateFeatureToggles(event.Content)
    }
}

// 注册所有监听器
client.Listen(&DatabaseConfigListener{})
client.Listen(&FeatureToggleListener{})
```

### 5.3 健康检查

将 Conflow 连接状态纳入应用健康检查：

```go
func HealthCheck() error {
    if client == nil || !client.IsConnected() {
        return fmt.Errorf("Conflow not connected")
    }

    // 检查配置是否是最新的
    stats := client.GetStats()
    if time.Since(stats.LastHeartbeat) > 2*time.Minute {
        return fmt.Errorf("Conflow connection stale")
    }

    return nil
}
```

### 5.4 监控指标

导出 Conflow 相关的监控指标：

```go
func ExportMetrics() {
    stats := client.GetStats()

    metrics.ConfigSubscriptionCount.Set(float64(stats.SubscriptionCount))
    metrics.ConfigCount.Set(float64(stats.ConfigCount))

    if stats.LastError != nil {
        metrics.ConflowErrors.Inc()
    }
}
```
