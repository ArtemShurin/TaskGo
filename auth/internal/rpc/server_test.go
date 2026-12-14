package rpc

import (
	"context"
	"errors"
	"testing"
	"time"

	pb "auth/auth/v1"
	"auth/internal/account"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type accounts struct{ hash string }

func (a *accounts) Create(_ context.Context, _ string, hash string) (int64, error) {
	if a.hash != "" {
		return 0, account.ErrExists
	}
	a.hash = hash
	return 7, nil
}
func (a *accounts) Lookup(ctx context.Context, email string) (int64, string, error) {
	if ctx.Err() != nil {
		return 0, "", ctx.Err()
	}
	if email == "db@example.org" {
		return 0, "", errors.New("private database detail")
	}
	return 7, a.hash, nil
}

func TestSessionRPC(t *testing.T) {
	s := Server{Accounts: account.New(&accounts{}, make([]byte, 32), time.Minute)}
	valid := &pb.Credentials{Email: "test@example.org", Password: "my-test-password"}
	for _, tt := range []struct {
		name     string
		register bool
		in       *pb.Credentials
		want     codes.Code
	}{
		{"invalid", true, &pb.Credentials{}, codes.InvalidArgument},
		{"new", true, valid, codes.OK}, {"duplicate", true, valid, codes.AlreadyExists},
		{"login", false, valid, codes.OK},
		{"wrong", false, &pb.Credentials{Email: valid.Email, Password: "different"}, codes.Unauthenticated},
		{"offline", false, &pb.Credentials{Email: "db@example.org", Password: valid.Password}, codes.Internal},
		{"canceled", false, valid, codes.Canceled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.want == codes.Canceled {
				cancel()
			}
			call := s.Login
			if tt.register {
				call = s.Register
			}
			got, err := call(ctx, tt.in)
			if status.Code(err) != tt.want {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if err == nil && (got.ExpiresIn != 60 || got.AccessToken == "") {
				t.Fatal("missing session")
			}
			if err != nil && got != nil {
				t.Fatal("unexpected session")
			}
			if tt.want == codes.Internal && status.Convert(err).Message() != "internal server error" {
				t.Fatal("exposed internal error")
			}
		})
	}
}
