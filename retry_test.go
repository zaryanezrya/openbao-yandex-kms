package yandexkms

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRetryEventuallySucceeds(t *testing.T) {
	calls := 0
	err := retryOperation(context.Background(), func() error {
		calls++
		if calls < 3 {
			return status.Error(codes.Unavailable, "temporary")
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("retryOperation: calls=%d, err=%v", calls, err)
	}
}

func TestRetryLimit(t *testing.T) {
	calls := 0
	err := retryOperation(context.Background(), func() error {
		calls++
		return status.Error(codes.Unavailable, "still unavailable")
	})
	if status.Code(err) != codes.Unavailable || calls != maxOperationAttempts {
		t.Fatalf("retryOperation: calls=%d, err=%v", calls, err)
	}
}

func TestRetryDoesNotHidePermanentErrors(t *testing.T) {
	calls := 0
	err := retryOperation(context.Background(), func() error {
		calls++
		return status.Error(codes.PermissionDenied, "denied")
	})
	if status.Code(err) != codes.PermissionDenied || calls != 1 {
		t.Fatalf("retryOperation: calls=%d, err=%v", calls, err)
	}
}

func TestRetryHonorsContextTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	calls := 0
	err := retryOperation(ctx, func() error {
		calls++
		return status.Error(codes.Unavailable, "temporary")
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("operation called %d times after deadline", calls)
	}
}
