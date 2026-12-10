package yandexkms

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	maxOperationAttempts = 3
	initialRetryDelay    = 100 * time.Millisecond
)

func retryOperation(ctx context.Context, operation func() error) error {
	delay := initialRetryDelay
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := operation()
		if err == nil {
			return nil
		}
		code := status.Code(err)
		if attempt == maxOperationAttempts || (code != codes.Unavailable && code != codes.DeadlineExceeded && code != codes.ResourceExhausted) {
			return err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		delay *= 2
	}
}
