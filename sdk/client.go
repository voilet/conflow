package sdk

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	confproto "github.com/voilet/conflow/sdk/confproto"
)

// ClientConfig 客户端配置
type ClientConfig struct {
	// 服务器连接
	ServerAddr string        // 服务器地址 (host:port)
	Timeout    time.Duration // 请求超时

	// 设备标识
	DeviceID string            // 设备ID（可选，自动生成）
	Labels   map[string]string // 设备标签
	GroupID  string            // 目标分组ID（可选）

	// 订阅配置
	DefaultNamespace string // 默认命名空间
	DefaultGroup     string // 默认分组

	// 本地缓存
	EnableCache bool   // 启用本地缓存
	CacheDir    string // 缓存目录

	// 文件存储
	EnableFileSave bool   // 启用文件保存
	FileDir        string // 文件保存目录

	// 重连配置
	EnableAutoReconnect bool          // 启用自动重连
	ReconnectInterval   time.Duration // 重连间隔
	MaxRetries          int           // 最大重试次数

	// 日志
	Logger   Logger
	LogLevel string
}

// DefaultConfig 返回默认配置
func DefaultConfig() *ClientConfig {
	return &ClientConfig{
		ServerAddr:          "localhost:9090",
		Timeout:             30 * time.Second,
		DefaultNamespace:    "default",
		DefaultGroup:        "DEFAULT_GROUP",
		EnableCache:         true,
		CacheDir:            "/tmp/conflow/cache",
		EnableAutoReconnect: true,
		ReconnectInterval:   5 * time.Second,
		MaxRetries:          10,
		Logger:              &DefaultLogger{},
		LogLevel:            "info",
	}
}

// Validate 验证配置
func (c *ClientConfig) Validate() error {
	if c.ServerAddr == "" {
		return ErrInvalidServerAddr
	}
	if c.Timeout <= 0 {
		c.Timeout = 30 * time.Second
	}
	if c.ReconnectInterval <= 0 {
		c.ReconnectInterval = 5 * time.Second
	}
	if c.MaxRetries <= 0 {
		c.MaxRetries = 10
	}
	if c.Logger == nil {
		c.Logger = &DefaultLogger{}
	}
	return nil
}

// Client 客户端接口
type Client interface {
	// 连接管理
	Connect(ctx context.Context) error
	Close() error
	IsConnected() bool

	// 配置订阅
	Subscribe(ctx context.Context, req *SubscribeRequest) (*Subscription, error)
	Unsubscribe(subscriptionID string) error
	UnsubscribeAll() error

	// 配置获取
	GetConfig(ctx context.Context, namespace, group, dataID string) (*Config, error)
	GetAllConfigs(ctx context.Context) ([]*Config, error)

	// 配置监听
	Listen(listener ConfigListener) error
	Unlisten(listener ConfigListener) error

	// 状态
	GetStats() *ClientStats

	// 配置加载（使用 viper）
	GetConfigLoader() *ConfigLoader
	GetConfigValue(namespace, group, dataID, key string) (interface{}, error)
	ReloadConfig(namespace, group, dataID string) error
}

// client 客户端实现
type client struct {
	config  *ClientConfig
	conn    *grpcConn
	subs    *subscriptionManager
	cache   *cacheManager
	reconn  *reconnectManager
	stats   *clientStats
	loader  *ConfigLoader // 配置加载器

	mu     sync.RWMutex
	ctx    context.Context
	cancel context.CancelFunc
}

// NewClient 创建客户端
func NewClient(config *ClientConfig) (Client, error) {
	if config == nil {
		config = DefaultConfig()
	}

	if err := config.Validate(); err != nil {
		return nil, err
	}

	// 自动生成 DeviceID
	if config.DeviceID == "" {
		config.DeviceID = generateDeviceID()
	}

	ctx, cancel := context.WithCancel(context.Background())

	// 创建配置加载器（如果启用了文件保存）
	var loader *ConfigLoader
	if config.EnableFileSave && config.FileDir != "" {
		loader = NewConfigLoader(config.FileDir)
	}

	c := &client{
		config: config,
		ctx:    ctx,
		cancel: cancel,
		subs:   newSubscriptionManager(),
		cache:   newCacheManager(config),
		reconn: newReconnectManager(config),
		stats:  newClientStats(),
		loader: loader,
	}

	return c, nil
}

// Connect 连接到服务器
func (c *client) Connect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	conn, err := dialGRPC(ctx, c.config.ServerAddr, c.config.DeviceID, c.config.Logger)
	if err != nil {
		return err
	}

	c.conn = conn
	c.stats.connectedAt = time.Now()

	// 启动接收循环
	go c.receiveLoop()

	// 启动心跳
	go c.heartbeatLoop()

	return nil
}

// Close 关闭连接
func (c *client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cancel()

	if c.conn != nil {
		c.conn.Close()
	}

	c.subs.Close()
	c.cache.Close()

	return nil
}

// IsConnected 检查是否已连接
func (c *client) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.conn != nil && c.conn.Ready()
}

// Subscribe 订阅配置
func (c *client) Subscribe(ctx context.Context, req *SubscribeRequest) (*Subscription, error) {
	if !c.IsConnected() {
		return nil, ErrNotConnected
	}

	sub := c.subs.Create(req)

	// 发送订阅请求
	subReq := &confproto.SubscribeRequest{
		DeviceId:      c.config.DeviceID,
		Namespace:     req.Namespace,
		Group:         req.Group,
		DataIds:       req.DataIDs,
		Labels:        c.config.Labels,
		ClientVersion: Version,
		Hostname:      getHostname(),
		SubscribeAll:  req.SubscribeAll,
	}

	if err := c.conn.Send(subReq); err != nil {
		return nil, err
	}

	c.config.Logger.Infof("Subscribed to %s/%s: %v", req.Namespace, req.Group, req.DataIDs)
	return sub, nil
}

// Unsubscribe 取消订阅
func (c *client) Unsubscribe(subscriptionID string) error {
	return c.subs.Remove(subscriptionID)
}

// UnsubscribeAll 取消所有订阅
func (c *client) UnsubscribeAll() error {
	return c.subs.RemoveAll()
}

// GetConfig 获取配置
func (c *client) GetConfig(ctx context.Context, namespace, group, dataID string) (*Config, error) {
	// 先从缓存获取
	if cfg := c.cache.Get(namespace, group, dataID); cfg != nil {
		return cfg, nil
	}

	// 缓存未命中，返回未找到
	return nil, ErrConfigNotFound
}

// GetAllConfigs 获取所有配置
func (c *client) GetAllConfigs(ctx context.Context) ([]*Config, error) {
	return c.cache.GetAll(), nil
}

// Listen 监听配置变更
func (c *client) Listen(listener ConfigListener) error {
	return c.subs.AddListener(listener)
}

// Unlisten 取消监听
func (c *client) Unlisten(listener ConfigListener) error {
	return c.subs.RemoveListener(listener)
}

// GetStats 获取统计信息
func (c *client) GetStats() *ClientStats {
	c.stats.mu.Lock()
	defer c.stats.mu.Unlock()

	return &ClientStats{
		ConnectedAt:       c.stats.connectedAt,
		LastError:         c.stats.lastError,
		LastHeartbeat:     c.stats.lastHeartbeat,
		SubscriptionCount: c.subs.Count(),
		ConfigCount:       c.cache.Count(),
	}
}

// GetConfigLoader 获取配置加载器
func (c *client) GetConfigLoader() *ConfigLoader {
	return c.loader
}

// GetConfigValue 获取配置值
func (c *client) GetConfigValue(namespace, group, dataID, key string) (interface{}, error) {
	if c.loader == nil {
		return nil, fmt.Errorf("config loader not initialized")
	}
	v, err := c.loader.GetViper(namespace, group, dataID)
	if err != nil {
		return nil, err
	}
	return v.Get(key), nil
}

// ReloadConfig 重新加载配置
func (c *client) ReloadConfig(namespace, group, dataID string) error {
	if c.loader == nil {
		return fmt.Errorf("config loader not initialized")
	}
	return c.loader.ReloadConfig(namespace, group, dataID)
}

// receiveLoop 接收循环
func (c *client) receiveLoop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		default:
		}

		push, err := c.conn.Recv()
		if err != nil {
			c.stats.mu.Lock()
			c.stats.lastError = err
			c.stats.mu.Unlock()

			c.config.Logger.Errorf("Receive error: %v", err)

			// 触发重连
			if c.config.EnableAutoReconnect {
				c.reconn.Schedule()
			}
			return
		}

		c.handleConfigPush(push)
	}
}

// handleConfigPush 处理配置推送
func (c *client) handleConfigPush(push *confproto.ConfigPush) {
	event := &ConfigChangeEvent{
		Namespace:   push.Namespace,
		Group:       push.Group,
		DataID:      push.DataId,
		Content:     push.Content,
		ContentType: push.ContentType,
		Version:     push.Version,
		MD5:         push.Md5,
		Timestamp:   time.Unix(push.Timestamp, 0),
		Type:        convertChangeType(push.ChangeType),
		Tags:        push.Tags,
		Metadata:    push.Metadata,
	}

	c.config.Logger.Infof("Config changed: %s/%s (%s)", push.Namespace, push.DataId, event.Type)

	// 更新缓存
	c.cache.Update(event)

	// 通知订阅者
	c.subs.Notify(event)

	// 发送确认
	ack := &confproto.ConfigAck{
		DeviceId:  c.config.DeviceID,
		Namespace: push.Namespace,
		Group:     push.Group,
		DataId:    push.DataId,
		Version:   push.Version,
		Md5:       push.Md5,
		Success:   true,
	}

	if err := c.conn.Send(ack); err != nil {
		c.config.Logger.Errorf("Failed to send ack: %v", err)
	}

	// 保存文件并动态加载配置
	if c.config.EnableFileSave {
		if err := c.saveConfigToFile(event); err != nil {
			c.config.Logger.Errorf("Failed to save config to file: %v", err)
		} else {
			// 使用配置加载器动态加载配置
			if c.loader != nil {
				if err := c.loader.LoadConfig(event); err != nil {
					c.config.Logger.Errorf("Failed to load config: %v", err)
				} else {
					c.config.Logger.Infof("Config loaded dynamically: %s/%s/%s", event.Namespace, event.Group, event.DataID)
				}
			}
		}
	}
}

// convertChangeType 转换变更类型
func convertChangeType(ct confproto.ChangeType) ChangeType {
	switch ct {
	case confproto.ChangeType_CHANGE_CREATE:
		return ChangeCreate
	case confproto.ChangeType_CHANGE_UPDATE:
		return ChangeUpdate
	case confproto.ChangeType_CHANGE_DELETE:
		return ChangeDelete
	default:
		return ChangeUnknown
	}
}

// saveConfigToFile 保存配置到文件
func (c *client) saveConfigToFile(event *ConfigChangeEvent) error {
	if c.config.FileDir == "" {
		return nil
	}

	dir := c.config.FileDir
	if event.Namespace != "" {
		dir = filepath.Join(dir, event.Namespace)
		if event.Group != "" {
			dir = filepath.Join(dir, event.Group)
		}
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config dir: %w", err)
	}

	filePath := filepath.Join(dir, event.DataID)
	if err := os.WriteFile(filePath, []byte(event.Content), 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	c.config.Logger.Infof("Config saved to file: %s", filePath)
	return nil
}

// heartbeatLoop 心跳循环
func (c *client) heartbeatLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			c.sendHeartbeat()
		}
	}
}

// sendHeartbeat 发送心跳
func (c *client) sendHeartbeat() {
	if !c.IsConnected() {
		return
	}

	req := &confproto.HeartbeatRequest{
		DeviceId:  c.config.DeviceID,
		Timestamp: time.Now().Unix(),
	}

	if err := c.conn.Send(req); err != nil {
		c.config.Logger.Errorf("Failed to send heartbeat: %v", err)
		return
	}

	c.stats.mu.Lock()
	c.stats.lastHeartbeat = time.Now()
	c.stats.mu.Unlock()
}

// generateDeviceID 生成设备ID
func generateDeviceID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// 降级到时间戳
		return fmt.Sprintf("device-%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("device-%x", b)
}

// getHostname 获取主机名
func getHostname() string {
	hostname, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return hostname
}

// Version SDK 版本
const Version = "1.0.0"

// clientStats 客户端统计信息
type clientStats struct {
	mu             sync.Mutex
	connectedAt    time.Time
	lastError      error
	lastHeartbeat  time.Time
}

func newClientStats() *clientStats {
	return &clientStats{}
}
