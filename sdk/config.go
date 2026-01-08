package sdk

import (
	"context"
	"time"
)

// Config 配置对象
type Config struct {
	// 标识信息
	Namespace   string
	Group       string
	DataID      string

	// 内容
	Content     string
	ContentType string

	// 版本信息
	Version     int64
	MD5         string

	// 时间戳
	UpdatedAt   time.Time

	// 标签
	Tags        []string

	// 扩展元数据
	Metadata    map[string]string
}

// Key 返回配置的唯一键
func (c *Config) Key() string {
	return c.Namespace + ":" + c.Group + ":" + c.DataID
}

// Clone 克隆配置
func (c *Config) Clone() *Config {
	tags := make([]string, len(c.Tags))
	copy(tags, c.Tags)

	metadata := make(map[string]string)
	for k, v := range c.Metadata {
		metadata[k] = v
	}

	return &Config{
		Namespace:   c.Namespace,
		Group:       c.Group,
		DataID:      c.DataID,
		Content:     c.Content,
		ContentType: c.ContentType,
		Version:     c.Version,
		MD5:         c.MD5,
		UpdatedAt:   c.UpdatedAt,
		Tags:        tags,
		Metadata:    metadata,
	}
}

// SubscribeRequest 订阅请求
type SubscribeRequest struct {
	// 标识信息
	Namespace string   // 命名空间
	Group     string   // 分组
	DataIDs   []string // 订阅的配置ID列表（"*" 表示订阅所有）

	// 回调处理
	OnChange OnChangeFunc

	// 本地存储
	EnableCache bool              // 启用本地缓存
	SubscribeAll bool              // 订阅所有配置

	// 文件存储
	SaveToFile bool   // 保存到文件
	FileDir    string // 文件保存目录
}

// ConfigChangeEvent 配置变更事件
type ConfigChangeEvent struct {
	Namespace   string
	Group       string
	DataID      string
	Content     string
	ContentType string
	Version     int64
	MD5         string
	Timestamp   time.Time
	Type        ChangeType
	Tags        []string
	Metadata    map[string]string
}

// ChangeType 变更类型
type ChangeType int

const (
	ChangeUnknown ChangeType = iota
	ChangeCreate
	ChangeUpdate
	ChangeDelete
)

func (t ChangeType) String() string {
	switch t {
	case ChangeCreate:
		return "CREATE"
	case ChangeUpdate:
		return "UPDATE"
	case ChangeDelete:
		return "DELETE"
	default:
		return "UNKNOWN"
	}
}

// OnChangeFunc 配置变更回调函数
type OnChangeFunc func(event *ConfigChangeEvent)

// ConfigListener 配置监听器接口
type ConfigListener interface {
	OnConfigChange(event *ConfigChangeEvent)
}

// Subscription 订阅对象
type Subscription struct {
	ID         string
	Namespace  string
	Group      string
	DataIDs    []string
	OnChange   OnChangeFunc
	cancelFunc context.CancelFunc
}

// Unsubscribe 取消订阅
func (s *Subscription) Unsubscribe() error {
	if s.cancelFunc != nil {
		s.cancelFunc()
	}
	return nil
}

// ClientStats 客户端统计信息
type ClientStats struct {
	ConnectedAt      time.Time
	LastError        error
	LastHeartbeat    time.Time
	SubscriptionCount int
	ConfigCount       int
}

// Clone 克隆统计信息
func (s *ClientStats) Clone() *ClientStats {
	return &ClientStats{
		ConnectedAt:      s.ConnectedAt,
		LastError:        s.LastError,
		LastHeartbeat:    s.LastHeartbeat,
		SubscriptionCount: s.SubscriptionCount,
		ConfigCount:       s.ConfigCount,
	}
}
