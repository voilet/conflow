package sdk

import (
	"context"
	"fmt"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/connectivity"

	confproto "github.com/conflow/sdk-go/sdk/confproto"
)

// grpcConn gRPC 连接包装
type grpcConn struct {
	// 配置
	serverAddr string
	deviceID   string

	// gRPC 连接
	clientConn *grpc.ClientConn
	client     confproto.ConfigServiceClient

	// 双向流 - 用于订阅
	stream      confproto.ConfigService_SubscribeClient
	streamMu    sync.RWMutex
	streamReady bool

	// 状态
	mu     sync.RWMutex
	ready  bool
	ctx    context.Context
	cancel context.CancelFunc

	// 消息通道
	sendCh    chan *confproto.SubscribeRequest
	recvCh    chan *confproto.ConfigPush

	// 错误
	err   error
	errCh chan error

	// 日志
	logger Logger
}

// dialGRPC 建立 gRPC 连接
func dialGRPC(ctx context.Context, addr string, deviceID string, logger Logger) (*grpcConn, error) {
	// 创建带超时的连接上下文
	dialCtx, dialCancel := context.WithTimeout(ctx, 30*time.Second)
	defer dialCancel()

	// 建立连接
	conn, err := grpc.DialContext(dialCtx, addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                10 * time.Second,
			Timeout:             3 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(4*1024*1024), // 4MB
			grpc.MaxCallSendMsgSize(4*1024*1024), // 4MB
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to server %s: %w", addr, err)
	}

	// 创建客户端
	client := confproto.NewConfigServiceClient(conn)

	// 创建流
	stream, err := client.Subscribe(ctx)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to create subscribe stream: %w", err)
	}

	connCtx, connCancel := context.WithCancel(context.Background())

	c := &grpcConn{
		serverAddr:  addr,
		deviceID:    deviceID,
		clientConn:  conn,
		client:      client,
		stream:      stream,
		streamReady: true,
		ctx:         connCtx,
		cancel:      connCancel,
		sendCh:      make(chan *confproto.SubscribeRequest, 100),
		recvCh:      make(chan *confproto.ConfigPush, 100),
		errCh:       make(chan error, 1),
		logger:      logger,
		ready:       true,
	}

	// 启动发送和接收循环
	go c.sendLoop()
	go c.recvLoop()

	return c, nil
}

// sendLoop 发送循环
func (c *grpcConn) sendLoop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case msg := <-c.sendCh:
			c.streamMu.Lock()
			if !c.streamReady || c.stream == nil {
				c.streamMu.Unlock()
				continue
			}

			err := c.stream.Send(msg)
			c.streamMu.Unlock()

			if err != nil {
				c.mu.Lock()
				c.err = err
				c.ready = false
				c.mu.Unlock()

				// 检查是否是 EOF 错误
				if status.Code(err) == codes.Unavailable ||
					status.Code(err) == codes.Internal ||
					err == context.Canceled {
					c.errCh <- err
					return
				}
			}
		}
	}
}

// recvLoop 接收循环
func (c *grpcConn) recvLoop() {
	for {
		c.streamMu.RLock()
		if !c.streamReady || c.stream == nil {
			c.streamMu.RUnlock()
			return
		}
		c.streamMu.RUnlock()

		push, err := c.stream.Recv()
		if err != nil {
			c.mu.Lock()
			c.err = err
			c.ready = false
			c.mu.Unlock()

			c.errCh <- err
			return
		}

		select {
		case c.recvCh <- push:
		case <-c.ctx.Done():
			return
		}
	}
}

// Send 发送订阅请求
func (c *grpcConn) Send(msg interface{}) error {
	c.mu.RLock()
	if !c.ready {
		c.mu.RUnlock()
		return fmt.Errorf("connection not ready")
	}
	c.mu.RUnlock()

	switch m := msg.(type) {
	case *confproto.SubscribeRequest:
		select {
		case c.sendCh <- m:
			return nil
		case <-c.ctx.Done():
			return fmt.Errorf("connection closed")
		case <-time.After(5 * time.Second):
			return fmt.Errorf("send timeout")
		}
	case *confproto.ConfigAck:
		// Ack 使用独立的 RPC
		_, err := c.client.Ack(c.ctx, m)
		return err
	case *confproto.HeartbeatRequest:
		// 心跳使用独立的 RPC
		_, err := c.client.Heartbeat(c.ctx, m)
		return err
	default:
		return fmt.Errorf("unknown message type: %T", msg)
	}
}

// Recv 接收消息（阻塞）
func (c *grpcConn) Recv() (*confproto.ConfigPush, error) {
	select {
	case push := <-c.recvCh:
		return push, nil
	case err := <-c.errCh:
		return nil, err
	case <-c.ctx.Done():
		return nil, fmt.Errorf("connection closed")
	}
}

// RecvCtx 接收消息（支持上下文）
func (c *grpcConn) RecvCtx(ctx context.Context) (*confproto.ConfigPush, error) {
	select {
	case push := <-c.recvCh:
		return push, nil
	case err := <-c.errCh:
		return nil, err
	case <-c.ctx.Done():
		return nil, fmt.Errorf("connection closed")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Ready 检查连接是否就绪
func (c *grpcConn) Ready() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ready && c.clientConn != nil
}

// Close 关闭连接
func (c *grpcConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cancel()
	c.ready = false
	c.streamReady = false

	close(c.sendCh)
	close(c.recvCh)
	close(c.errCh)

	if c.clientConn != nil {
		return c.clientConn.Close()
	}
	return nil
}

// GetState 获取连接状态
func (c *grpcConn) GetState() connectivity.State {
	if c.clientConn == nil {
		return connectivity.Shutdown
	}
	return c.clientConn.GetState()
}

// GetError 获取最后的错误
func (c *grpcConn) GetError() error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.err
}
