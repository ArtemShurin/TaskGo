package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"gateway/internal/api"
	"ledger/app"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	timeout := api.DefaultTimeout
	if raw := os.Getenv("REQUEST_TIMEOUT"); raw != "" {
		value, err := time.ParseDuration(raw)
		if err != nil || value <= 0 {
			return fmt.Errorf("invalid REQUEST_TIMEOUT %q: expected a positive duration such as 2s", raw)
		}
		timeout = value
	}
	ctx := context.Background()
	svc, closeFn, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer closeFn()

	addr := ":8080"
	log.Printf("Gateway service started on %s (timeout %s)", addr, timeout)
	return http.ListenAndServe(addr, api.NewRouterWithTimeout(svc, timeout))
}
