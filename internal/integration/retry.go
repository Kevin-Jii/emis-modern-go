// Package integration（集成）提供的能力包括：外部临床系统契约、容错边界与适配能力。
//
// 文件名称：retry.go
// 功能说明：实现重试相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package integration

import (
	"context"
	"time"
)

// RetryPolicy 定义幂等外部调用允许的最大重试次数和两次尝试之间的固定等待时间。
type RetryPolicy struct {
	MaxRetries int
	Delay      time.Duration
}

// Do 只对调用方明确标记为幂等的操作执行重试；等待期间持续监听上下文取消并返回统一超时错误。
func Do(ctx context.Context, policy RetryPolicy, idempotent bool, operation func(context.Context) error) error {
	attempts := 1
	if idempotent && policy.MaxRetries > 0 {
		attempts += policy.MaxRetries
	}
	for attempt := 0; attempt < attempts; attempt++ {
		err := operation(ctx)
		if err == nil {
			return nil
		}
		if attempt == attempts-1 {
			return err
		}
		timer := time.NewTimer(policy.Delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return &Error{Kind: ErrorTimeout, System: "external", Operation: "retry", Err: ctx.Err()}
		case <-timer.C:
		}
	}
	return nil
}
