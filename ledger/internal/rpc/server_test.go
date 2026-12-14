package rpc

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"ledger/internal/service"
)

func TestErrorMapping(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code codes.Code
	}{
		{&service.ValidationError{Err: errors.New("bad amount")}, codes.InvalidArgument},
		{fmt.Errorf("date: %w", service.ErrInvalidPeriod), codes.InvalidArgument},
		{service.ErrBudgetExceeded, codes.FailedPrecondition},
		{fmt.Errorf("query: %w", context.Canceled), codes.Canceled},
		{context.DeadlineExceeded, codes.DeadlineExceeded},
		{errors.New("private database details"), codes.Internal},
	} {
		got := status.Convert(rpcError(tc.err))
		if got.Code() != tc.code {
			t.Errorf("%v: got %v, want %v", tc.err, got.Code(), tc.code)
		}
		if tc.code == codes.Internal && got.Message() != "internal server error" {
			t.Error("exposed internal error")
		}
	}
}
