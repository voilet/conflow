package sdk

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/viper"
)

// ConfigLoader 配置加载器，使用 viper 处理配置
type ConfigLoader struct {
	fileDir string
	vipers  map[string]*viper.Viper // key: namespace:group:dataID
	mu      sync.RWMutex
}

// NewConfigLoader 创建配置加载器
func NewConfigLoader(fileDir string) *ConfigLoader {
	return &ConfigLoader{
		fileDir: fileDir,
		vipers:  make(map[string]*viper.Viper),
	}
}

// LoadConfig 加载配置到 viper
func (l *ConfigLoader) LoadConfig(event *ConfigChangeEvent) error {
	if l.fileDir == "" {
		return fmt.Errorf("file directory not set")
	}

	// 构建文件路径
	dir := l.fileDir
	if event.Namespace != "" {
		dir = filepath.Join(dir, event.Namespace)
		if event.Group != "" {
			dir = filepath.Join(dir, event.Group)
		}
	}

	filePath := filepath.Join(dir, event.DataID)
	
	// 确保目录存在
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create config dir: %w", err)
	}

	// 保存配置内容到文件
	if err := os.WriteFile(filePath, []byte(event.Content), 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	// 创建或获取 viper 实例
	key := l.getKey(event.Namespace, event.Group, event.DataID)
	l.mu.Lock()
	defer l.mu.Unlock()

	v := viper.New()
	v.SetConfigFile(filePath)

	// 根据文件扩展名设置配置类型
	ext := strings.ToLower(filepath.Ext(event.DataID))
	switch ext {
	case ".yaml", ".yml":
		v.SetConfigType("yaml")
	case ".json":
		v.SetConfigType("json")
	case ".toml":
		v.SetConfigType("toml")
	case ".ini":
		v.SetConfigType("ini")
	case ".properties":
		v.SetConfigType("properties")
	default:
		// 尝试从 ContentType 判断
		if strings.Contains(event.ContentType, "yaml") || strings.Contains(event.ContentType, "yml") {
			v.SetConfigType("yaml")
		} else if strings.Contains(event.ContentType, "json") {
			v.SetConfigType("json")
		} else {
			v.SetConfigType("yaml") // 默认使用 yaml
		}
	}

	// 读取配置
	if err := v.ReadInConfig(); err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	// 启用配置热更新
	v.WatchConfig()

	// 保存 viper 实例
	l.vipers[key] = v

	return nil
}

// GetViper 获取指定配置的 viper 实例
func (l *ConfigLoader) GetViper(namespace, group, dataID string) (*viper.Viper, error) {
	key := l.getKey(namespace, group, dataID)
	l.mu.RLock()
	defer l.mu.RUnlock()

	v, exists := l.vipers[key]
	if !exists {
		return nil, fmt.Errorf("config not found: %s", key)
	}

	return v, nil
}

// ReloadConfig 重新加载配置
func (l *ConfigLoader) ReloadConfig(namespace, group, dataID string) error {
	key := l.getKey(namespace, group, dataID)
	l.mu.RLock()
	v, exists := l.vipers[key]
	l.mu.RUnlock()

	if !exists {
		return fmt.Errorf("config not found: %s", key)
	}

	// viper 会自动重新读取文件（如果启用了 WatchConfig）
	return v.ReadInConfig()
}

// UnloadConfig 卸载配置
func (l *ConfigLoader) UnloadConfig(namespace, group, dataID string) {
	key := l.getKey(namespace, group, dataID)
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.vipers, key)
}

// GetString 获取字符串配置值
func (l *ConfigLoader) GetString(namespace, group, dataID, key string) (string, error) {
	v, err := l.GetViper(namespace, group, dataID)
	if err != nil {
		return "", err
	}
	return v.GetString(key), nil
}

// GetInt 获取整数配置值
func (l *ConfigLoader) GetInt(namespace, group, dataID, key string) (int, error) {
	v, err := l.GetViper(namespace, group, dataID)
	if err != nil {
		return 0, err
	}
	return v.GetInt(key), nil
}

// GetBool 获取布尔配置值
func (l *ConfigLoader) GetBool(namespace, group, dataID, key string) (bool, error) {
	v, err := l.GetViper(namespace, group, dataID)
	if err != nil {
		return false, err
	}
	return v.GetBool(key), nil
}

// GetStringMap 获取字符串映射配置值
func (l *ConfigLoader) GetStringMap(namespace, group, dataID, key string) (map[string]interface{}, error) {
	v, err := l.GetViper(namespace, group, dataID)
	if err != nil {
		return nil, err
	}
	return v.GetStringMap(key), nil
}

// Unmarshal 将配置解析到结构体
func (l *ConfigLoader) Unmarshal(namespace, group, dataID string, v interface{}) error {
	viperInst, err := l.GetViper(namespace, group, dataID)
	if err != nil {
		return err
	}
	return viperInst.Unmarshal(v)
}

// getKey 生成配置键
func (l *ConfigLoader) getKey(namespace, group, dataID string) string {
	return fmt.Sprintf("%s:%s:%s", namespace, group, dataID)
}

// OnConfigChange 配置变更回调，用于动态加载
type OnConfigChange func(namespace, group, dataID string, v *viper.Viper)

// WatchConfig 监听配置变更
func (l *ConfigLoader) WatchConfig(namespace, group, dataID string, onChange OnConfigChange) error {
	v, err := l.GetViper(namespace, group, dataID)
	if err != nil {
		return err
	}

	// 设置配置变更回调
	v.OnConfigChange(func(e fsnotify.Event) {
		if onChange != nil {
			onChange(namespace, group, dataID, v)
		}
	})

	return nil
}
