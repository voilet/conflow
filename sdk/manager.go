package sdk

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ======================== subscriptionManager 订阅管理器 ========================

// subscriptionManager 订阅管理器
type subscriptionManager struct {
	mu        sync.RWMutex
	subs      map[string]*subscription
	listeners []ConfigListener
}

type subscription struct {
	id        string
	namespace string
	group     string
	dataIDs   []string
	onChange  OnChangeFunc
	ctx       context.Context
	cancel    context.CancelFunc
}

// newSubscriptionManager 创建订阅管理器
func newSubscriptionManager() *subscriptionManager {
	return &subscriptionManager{
		subs:      make(map[string]*subscription),
		listeners: make([]ConfigListener, 0),
	}
}

// Create 创建订阅
func (m *subscriptionManager) Create(req *SubscribeRequest) *Subscription {
	m.mu.Lock()
	defer m.mu.Unlock()

	id := generateSubscriptionID(req.Namespace, req.Group)
	ctx, cancel := context.WithCancel(context.Background())

	sub := &subscription{
		id:        id,
		namespace: req.Namespace,
		group:     req.Group,
		dataIDs:   req.DataIDs,
		onChange:  req.OnChange,
		ctx:       ctx,
		cancel:    cancel,
	}

	m.subs[id] = sub

	return &Subscription{
		ID:         id,
		Namespace:  req.Namespace,
		Group:      req.Group,
		DataIDs:    req.DataIDs,
		OnChange:   req.OnChange,
		cancelFunc: cancel,
	}
}

// Remove 移除订阅
func (m *subscriptionManager) Remove(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	sub, exists := m.subs[id]
	if !exists {
		return ErrSubscriptionNotFound
	}

	sub.cancel()
	delete(m.subs, id)
	return nil
}

// RemoveAll 移除所有订阅
func (m *subscriptionManager) RemoveAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, sub := range m.subs {
		sub.cancel()
	}

	m.subs = make(map[string]*subscription)
	return nil
}

// Count 返回订阅数量
func (m *subscriptionManager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.subs)
}

// AddListener 添加监听器
func (m *subscriptionManager) AddListener(listener ConfigListener) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.listeners = append(m.listeners, listener)
	return nil
}

// RemoveListener 移除监听器
func (m *subscriptionManager) RemoveListener(listener ConfigListener) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, l := range m.listeners {
		if l == listener {
			m.listeners = append(m.listeners[:i], m.listeners[i+1:]...)
			return nil
		}
	}
	return ErrSubscriptionNotFound
}

// Notify 通知订阅
func (m *subscriptionManager) Notify(event *ConfigChangeEvent) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, sub := range m.subs {
		if m.matchSubscription(sub, event) {
			if sub.onChange != nil {
				go sub.onChange(event)
			}
		}
	}
}

// NotifyListeners 通知监听器
func (m *subscriptionManager) NotifyListeners(event *ConfigChangeEvent) {
	m.mu.RLock()
	listeners := make([]ConfigListener, len(m.listeners))
	copy(listeners, m.listeners)
	m.mu.RUnlock()

	for _, listener := range listeners {
		go listener.OnConfigChange(event)
	}
}

// Close 关闭管理器
func (m *subscriptionManager) Close() {
	m.RemoveAll()
}

// matchSubscription 检查事件是否匹配订阅
func (m *subscriptionManager) matchSubscription(sub *subscription, event *ConfigChangeEvent) bool {
	if sub.namespace != "" && sub.namespace != event.Namespace {
		return false
	}
	if sub.group != "" && sub.group != event.Group {
		return false
	}

	// 检查 dataIDs
	if len(sub.dataIDs) == 0 {
		return true
	}

	for _, dataID := range sub.dataIDs {
		if dataID == "*" || dataID == event.DataID {
			return true
		}
	}

	return false
}

// ======================== cacheManager 缓存管理器 ========================

// cacheManager 缓存管理器
type cacheManager struct {
	mu    sync.RWMutex
	cache map[string]*Config
	dir   string
}

// newCacheManager 创建缓存管理器
func newCacheManager(config *ClientConfig) *cacheManager {
	cm := &cacheManager{
		cache: make(map[string]*Config),
		dir:   config.CacheDir,
	}

	if config.EnableCache {
		cm.loadFromDisk()
	}

	return cm
}

// Get 获取配置
func (m *cacheManager) Get(namespace, group, dataID string) *Config {
	m.mu.RLock()
	defer m.mu.RUnlock()

	key := namespace + ":" + group + ":" + dataID
	return m.cache[key]
}

// GetAll 获取所有配置
func (m *cacheManager) GetAll() []*Config {
	m.mu.RLock()
	defer m.mu.RUnlock()

	configs := make([]*Config, 0, len(m.cache))
	for _, cfg := range m.cache {
		configs = append(configs, cfg.Clone())
	}
	return configs
}

// Count 返回配置数量
func (m *cacheManager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.cache)
}

// Update 更新配置
func (m *cacheManager) Update(event *ConfigChangeEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := event.Namespace + ":" + event.Group + ":" + event.DataID

	if event.Type == ChangeDelete {
		delete(m.cache, key)
		return
	}

	cfg := &Config{
		Namespace:   event.Namespace,
		Group:       event.Group,
		DataID:      event.DataID,
		Content:     event.Content,
		ContentType: event.ContentType,
		Version:     event.Version,
		MD5:         event.MD5,
		UpdatedAt:   event.Timestamp,
		Tags:        event.Tags,
		Metadata:    event.Metadata,
	}

	m.cache[key] = cfg

	// 持久化到磁盘
	m.saveToDisk(cfg)
}

// Close 关闭缓存
func (m *cacheManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.cache = make(map[string]*Config)
}

// saveToDisk 保存到磁盘
func (m *cacheManager) saveToDisk(cfg *Config) error {
	if m.dir == "" {
		return nil
	}
	// 实际实现需要文件操作
	return nil
}

// loadFromDisk 从磁盘加载
func (m *cacheManager) loadFromDisk() {
	// 实际实现需要文件操作
}

// ======================== reconnectManager 重连管理器 ========================

// reconnectManager 重连管理器
type reconnectManager struct {
	config       *ClientConfig
	mu           sync.Mutex
	reconnectCh  chan struct{}
	currentRetry int
	scheduled    bool
}

// newReconnectManager 创建重连管理器
func newReconnectManager(config *ClientConfig) *reconnectManager {
	return &reconnectManager{
		config:      config,
		reconnectCh: make(chan struct{}, 1),
	}
}

// Schedule 安排重连
func (m *reconnectManager) Schedule() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.scheduled {
		return
	}

	m.scheduled = true

	go func() {
		time.Sleep(m.config.ReconnectInterval)
		m.reconnectCh <- struct{}{}
		m.mu.Lock()
		m.scheduled = false
		m.mu.Unlock()
	}()
}

// NextRetry 等待下次重连
func (m *reconnectManager) NextRetry() <-chan struct{} {
	return m.reconnectCh
}

// Reset 重置重连计数
func (m *reconnectManager) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.currentRetry = 0
}

// ======================== 辅助函数 ========================

// generateSubscriptionID 生成订阅ID
func generateSubscriptionID(namespace, group string) string {
	return fmt.Sprintf("%s:%s:%d", namespace, group, time.Now().UnixNano())
}
