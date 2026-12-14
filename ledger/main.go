package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"ledger/app"
	"ledger/internal/rpc"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	svc, closeFn, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer closeFn()
	if len(os.Args) > 1 && os.Args[1] == "demo" {
		return demo(ctx, svc)
	}
	port := os.Getenv("LEDGER_PORT")
	if port == "" {
		port = "50051"
	}
	addr := net.JoinHostPort("0.0.0.0", port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	server := rpc.NewServer(svc)
	go func() { <-ctx.Done(); server.GracefulStop() }()
	log.Printf("Ledger gRPC listening on %s", addr)
	return server.Serve(listener)
}
