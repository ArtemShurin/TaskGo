package rpc

import (
	"context"
	"errors"
	"log"

	pb "auth/auth/v1"
	"auth/internal/account"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedAuthServiceServer
	Accounts *account.Service
}

func (s *Server) Register(ctx context.Context, in *pb.Credentials) (*pb.Session, error) {
	return s.authenticate(ctx, in, true)
}
func (s *Server) Login(ctx context.Context, in *pb.Credentials) (*pb.Session, error) {
	return s.authenticate(ctx, in, false)
}
func (s *Server) authenticate(ctx context.Context, in *pb.Credentials, register bool) (*pb.Session, error) {
	token, ttl, err := s.Accounts.Authenticate(ctx, in.Email, in.Password, register)
	switch {
	case err == nil:
		return &pb.Session{AccessToken: token, ExpiresIn: ttl}, nil
	case errors.Is(err, account.ErrInvalid):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, account.ErrCredentials):
		return nil, status.Error(codes.Unauthenticated, err.Error())
	case errors.Is(err, account.ErrExists):
		return nil, status.Error(codes.AlreadyExists, err.Error())
	case ctx.Err() != nil:
		return nil, status.FromContextError(ctx.Err()).Err()
	default:
		log.Print("account operation failed")
		return nil, status.Error(codes.Internal, "internal server error")
	}
}
