package integration

import (
	"context"
	"time"
)

// RetryPolicy controls retries for idempotent external reads.
type RetryPolicy struct {
	MaxRetries int
	Delay      time.Duration
}

// Do executes an external operation with bounded retries. Mutating operations
// must pass idempotent=false and are attempted exactly once.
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
