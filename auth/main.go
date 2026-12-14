package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	pb "auth/auth/v1"
	"auth/internal/account"
	"auth/internal/pg"
	"auth/internal/rpc"
	_ "github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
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
	ttl := time.Hour
	if raw := os.Getenv("JWT_TTL"); raw != "" {
		value, err := time.ParseDuration(raw)
		if err != nil || value < time.Second {
			return fmt.Errorf("invalid JWT_TTL")
		}
		ttl = value
	}
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("invalid DATABASE_URL")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("auth database unavailable")
	}
	port := os.Getenv("AUTH_PORT")
	if port == "" {
		port = "50052"
	}
	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return err
	}
	server := grpc.NewServer()
	pb.RegisterAuthServiceServer(server, &rpc.Server{Accounts: account.New(pg.Users{DB: db}, key, ttl)})
	log.Printf("Auth gRPC listening on :%s", port)
	return server.Serve(listener)
}
