package app

import (
	"context"
	"fmt"
	"log"

	"ledger/cache"
	"ledger/db"
	"ledger/internal/repository/pg"
	"ledger/internal/service"
)

func Open(ctx context.Context) (service.Service, func(), error) {
	dsn := db.DSNFromEnv()
	conn, err := db.Connect(ctx, dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("connect to PostgreSQL (check DATABASE_URL or DB_*): %w", err)
	}
	log.Printf("connected to database %s", db.Redact(dsn))
	var cached service.Cache
	cfg, err := cache.ConfigFromEnv()
	var client *cache.Store
	if err == nil {
		client, err = cache.Connect(ctx, cfg)
	}
	if err != nil {
		log.Printf("cache disabled, working without Redis: %v", err)
	} else {
		cached = client
		log.Printf("connected to redis %s (db %d)", cfg.Addr, cfg.DB)
	}
	repo := pg.New(conn)
	closeFn := func() {
		if client != nil {
			client.Close()
		}
		conn.Close()
	}
	return service.New(repo, repo, cached), closeFn, nil
}
