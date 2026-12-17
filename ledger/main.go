package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pressly/goose/v3"
	"ledger/app"
	"ledger/db"
	"ledger/internal/metrics"
	"ledger/internal/rpc"
	"ledger/migrations"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		conn, err := db.Connect(ctx, db.DSNFromEnv())
		if err != nil {
			return err
		}
		defer conn.Close()
		goose.SetBaseFS(migrations.FS)
		if err := goose.SetDialect("postgres"); err != nil {
			return err
		}
		return goose.UpContext(ctx, conn, ".")
	}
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
	defer listener.Close()
	if bind := os.Getenv("LEDGER_METRICS_ADDR"); bind != "" {
		ml, err := net.Listen("tcp", bind)
		if err != nil {
			return fmt.Errorf("metrics listener: %w", err)
		}
		httpServer := &http.Server{Handler: metrics.Handler(), ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 5 * time.Second}
		defer httpServer.Close()
		go func() {
			if err := httpServer.Serve(ml); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("metrics: %v", err)
			}
		}()
	}
	server := rpc.NewServer(svc)
	go func() { <-ctx.Done(); server.GracefulStop() }()
	log.Printf("Ledger gRPC listening on %s", addr)
	return server.Serve(listener)
}
