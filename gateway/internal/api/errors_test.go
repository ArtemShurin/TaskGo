package api

import (
	"net/http/httptest"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRPCStatus(t *testing.T) {
	for _, tc := range []struct {
		code    codes.Code
		http    int
		message string
	}{
		{codes.InvalidArgument, 400, "bad request"},
		{codes.FailedPrecondition, 409, "budget exceeded"},
		{codes.Aborted, 409, "budget exceeded"},
		{codes.DeadlineExceeded, 504, "request timed out or canceled"},
		{codes.Canceled, 504, "request timed out or canceled"},
		{codes.Internal, 500, "internal server error"},
		{codes.Unavailable, 500, "internal server error"},
	} {
		t.Run(tc.code.String(), func(t *testing.T) {
			rec := httptest.NewRecorder()
			msg := tc.message
			if tc.http >= 500 {
				msg = "private details"
			}
			writeRPCError(rec, httptest.NewRequest("GET", "/", nil), status.Error(tc.code, msg))
			assertStatus(t, rec, tc.http)
			assertErrorBody(t, rec, tc.message)
		})
	}
}
