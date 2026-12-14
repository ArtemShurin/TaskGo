package app

import (
	"context"
	"errors"
	"testing"
)

func TestOpenCanceledContext(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost:5432/cashapp_test?sslmode=disable")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	svc, closeFn, err := Open(ctx)
	if closeFn != nil {
		defer closeFn()
	}
	if !errors.Is(err, context.Canceled) || svc != nil || closeFn != nil {
		t.Fatalf("expected canceled initialization without resources, got %v", err)
	}
}
