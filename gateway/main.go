package main

import (
	"context"
	"log"
	"net/http"

	"gateway/internal/api"
	"ledger/app"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()
	svc, closeFn, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer closeFn()

	addr := ":8080"
	log.Printf("Gateway service started on %s", addr)
	return http.ListenAndServe(addr, api.NewRouter(svc))
}
