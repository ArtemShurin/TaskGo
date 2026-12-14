package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"testing"

	"ledger/dbtest"
	"ledger/internal/rpc"
	"ledger/internal/service"
)

// Gateway integration tests run this fixture in a separate process.
// Closing stdin stops the server and lets dbtest clean up its test data.
func TestRPCFixture(t *testing.T) {
	mode := os.Getenv("TASKGO_RPC_FIXTURE")
	if mode == "" {
		return
	}
	defer func() {
		if t.Skipped() {
			fmt.Println("SKIP")
		}
	}()
	var cache service.Cache
	if mode == "redis" {
		cache = dbtest.SetupCache(t)
	}
	server := rpc.NewServer(dbtest.NewService(t, cache))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { io.Copy(io.Discard, os.Stdin); server.Stop() }()
	fmt.Println(listener.Addr())
	if err := server.Serve(listener); err != nil {
		t.Fatal(err)
	}
}
