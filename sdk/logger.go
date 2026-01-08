package sdk

import "fmt"

// 错误定义
var (
	ErrInvalidServerAddr     = fmt.Errorf("invalid server address")
	ErrNotConnected         = fmt.Errorf("client not connected")
	ErrConfigNotFound        = fmt.Errorf("config not found")
	ErrSubscriptionNotFound  = fmt.Errorf("subscription not found")
	ErrAlreadySubscribed     = fmt.Errorf("already subscribed")
	ErrInvalidConfig         = fmt.Errorf("invalid configuration")
)

// Logger 日志接口
type Logger interface {
	Debugf(format string, args ...interface{})
	Infof(format string, args ...interface{})
	Warnf(format string, args ...interface{})
	Errorf(format string, args ...interface{})
}

// DefaultLogger 默认日志实现
type DefaultLogger struct{}

func (l *DefaultLogger) Debugf(format string, args ...interface{}) {
	// 默认不输出 debug
}

func (l *DefaultLogger) Infof(format string, args ...interface{}) {
	fmt.Printf("[INFO] "+format+"\n", args...)
}

func (l *DefaultLogger) Warnf(format string, args ...interface{}) {
	fmt.Printf("[WARN] "+format+"\n", args...)
}

func (l *DefaultLogger) Errorf(format string, args ...interface{}) {
	fmt.Printf("[ERROR] "+format+"\n", args...)
}

// NoopLogger 空日志实现
type NoopLogger struct{}

func (l *NoopLogger) Debugf(format string, args ...interface{}) {}
func (l *NoopLogger) Infof(format string, args ...interface{}) {}
func (l *NoopLogger) Warnf(format string, args ...interface{}) {}
func (l *NoopLogger) Errorf(format string, args ...interface{}) {}
