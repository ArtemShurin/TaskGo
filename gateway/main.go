package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	auth "gateway/auth/v1"
	"gateway/internal/api"
	pb "gateway/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/emptypb"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	key := []byte(os.Getenv("JWT_SECRET"))
	if len(key) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 bytes")
	}
	addrAuth := os.Getenv("AUTH_ADDR")
	if addrAuth == "" {
		addrAuth = "localhost:50052"
	}
	authConn, err := grpc.NewClient(addrAuth, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer authConn.Close()
	timeout := api.DefaultTimeout
	if raw := os.Getenv("REQUEST_TIMEOUT"); raw != "" {
		value, err := time.ParseDuration(raw)
		if err != nil || value <= 0 {
			return fmt.Errorf("invalid REQUEST_TIMEOUT %q: expected a positive duration such as 2s", raw)
		}
		timeout = value
	}
	target := os.Getenv("LEDGER_ADDR")
	if target == "" {
		target = "localhost:50051"
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	svc := pb.NewLedgerServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	_, err = svc.Ping(ctx, &emptypb.Empty{}, grpc.WaitForReady(true))
	cancel()
	if err != nil {
		return fmt.Errorf("Ledger %s: %w", target, err)
	}
	log.Printf("connected to Ledger gRPC at %s", target)
	port := os.Getenv("GATEWAY_PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port
	log.Printf("Gateway service started on %s (timeout %s)", addr, timeout)
	server := &http.Server{
		Addr:              addr,
		Handler:           api.NewRouter(svc, auth.NewAuthServiceClient(authConn), key, timeout),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       timeout + 5*time.Second,
		IdleTimeout:       time.Minute,
	}
	return server.ListenAndServe()
}
