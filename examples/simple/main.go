package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/voilet/conflow/sdk"
)

// ConfigListener 配置监听器实现
type MyConfigListener struct {
	AppName string
	Client  sdk.Client
}

func (l *MyConfigListener) OnConfigChange(event *sdk.ConfigChangeEvent) {
	log.Printf("[%s] Config changed:", l.AppName)
	log.Printf("  Namespace: %s", event.Namespace)
	log.Printf("  Group:     %s", event.Group)
	log.Printf("  DataID:    %s", event.DataID)
	log.Printf("  Type:      %s", event.Type)
	log.Printf("  Version:   %d", event.Version)

	switch event.Type {
	case sdk.ChangeCreate:
		log.Println("  Action:    New config created")
		l.reloadConfig(event)
	case sdk.ChangeUpdate:
		log.Println("  Action:    Config updated")
		// 重新加载应用配置
		l.reloadConfig(event)
	case sdk.ChangeDelete:
		log.Println("  Action:    Config deleted")
	}
}

func (l *MyConfigListener) reloadConfig(event *sdk.ConfigChangeEvent) {
	log.Printf("Reloading config: %s", event.DataID)

	// 使用 viper 动态加载配置
	loader := l.Client.GetConfigLoader()
	if loader == nil {
		log.Println("  Warning: Config loader not available")
		return
	}

	// 方式1: 直接获取配置值
	if event.DataID == "app.yaml" {
		port, err := loader.GetInt(event.Namespace, event.Group, event.DataID, "server.port")
		if err == nil {
			log.Printf("  Server port updated to: %d", port)
		}

		debug, err := loader.GetBool(event.Namespace, event.Group, event.DataID, "debug")
		if err == nil {
			log.Printf("  Debug mode: %v", debug)
		}
	}

	// 方式2: 解析到结构体
	if event.DataID == "app.yaml" {
		var appConfig AppConfig
		if err := loader.Unmarshal(event.Namespace, event.Group, event.DataID, &appConfig); err == nil {
			log.Printf("  Config loaded: Port=%d, Database=%s, Debug=%v",
				appConfig.ServerPort, appConfig.Database, appConfig.Debug)
		}
	}
}

// 配置结构（示例）
type AppConfig struct {
	ServerPort int    `mapstructure:"server_port" yaml:"server_port" json:"server_port"`
	Database   string `mapstructure:"database" yaml:"database" json:"database"`
	Debug      bool   `mapstructure:"debug" yaml:"debug" json:"debug"`
}

func main() {
	// 创建 Conflow 客户端
	client, err := sdk.NewClient(&sdk.ClientConfig{
		ServerAddr: "localhost:9090",
		DeviceID:   os.Getenv("DEVICE_ID"), // 可选，不填则自动生成
		GroupID:    "config-center-group",
		Labels: map[string]string{
			"app":     "my-app",
			"env":     "production",
			"version": "1.0.0",
		},
		EnableCache:    true,
		CacheDir:       "/tmp/conflow/cache",
		EnableFileSave: true,
		FileDir:        "/etc/myapp/config",
	})
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	// 连接到服务器
	ctx := context.Background()
	log.Println("Connecting to LinkEdge server...")
	if err := client.Connect(ctx); err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	log.Println("Connected!")

	// 注册配置监听器
	listener := &MyConfigListener{
		AppName: "MyApp",
		Client:  client,
	}
	if err := client.Listen(listener); err != nil {
		log.Printf("Warning: Failed to register listener: %v", err)
	}
	defer client.Unlisten(listener)

	// 订阅配置
	log.Println("Subscribing to configs...")
	sub, err := client.Subscribe(ctx, &sdk.SubscribeRequest{
		Namespace: "production",
		Group:     "app-group",
		DataIDs:   []string{"app.yaml", "database.yaml"},
		OnChange: func(event *sdk.ConfigChangeEvent) {
			log.Printf("[OnChange] Config changed: %s", event.DataID)
			if event.Type == sdk.ChangeUpdate {
				listener.reloadConfig(event)
			}
		},
		EnableCache: true,
		SaveToFile:  true,
		FileDir:     "/etc/myapp/config",
	})
	if err != nil {
		log.Fatalf("Failed to subscribe: %v", err)
	}
	defer sub.Unsubscribe()

	// 获取当前配置
	log.Println("Fetching current configs...")
	configs, err := client.GetAllConfigs(ctx)
	if err != nil {
		log.Printf("Warning: Failed to get configs: %v", err)
	} else {
		log.Printf("Found %d config(s)", len(configs))
		for _, cfg := range configs {
			log.Printf("  - %s/%s: version=%d", cfg.Namespace, cfg.DataID, cfg.Version)
		}
	}

	// 演示如何使用配置加载器读取配置值
	loader := client.GetConfigLoader()
	if loader != nil {
		log.Println("\n=== 使用 viper 读取配置值 ===")

		// 尝试读取配置值（如果配置已加载）
		if port, err := loader.GetInt("production", "app-group", "app.yaml", "server.port"); err == nil {
			log.Printf("Server port: %d", port)
		} else {
			log.Printf("Config not loaded yet: %v", err)
		}

		// 解析配置到结构体
		var appConfig AppConfig
		if err := loader.Unmarshal("production", "app-group", "app.yaml", &appConfig); err == nil {
			log.Printf("App config: %+v", appConfig)
		} else {
			log.Printf("Config not loaded yet: %v", err)
		}
	}

	// 应用启动
	log.Println("Application started. Press Ctrl+C to exit.")

	// 模拟应用运行
	go runApplication()

	// 等待退出信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("Shutting down...")
}

func runApplication() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		// 定期任务
		log.Println("Application running...")
		// 这里可以定期读取配置值，配置会自动热更新
	}
}
