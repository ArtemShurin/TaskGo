package app

import (
	"context"
	"fmt"
	"log"
	"time"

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
	if err != nil {
		log.Printf("cache disabled, invalid Redis configuration: %v", err)
	} else {
		// Keep the pool even when the startup probe fails. A later GET can
		// establish a fresh connection without a background retry loop.
		client = &cache.Store{Client: cache.NewClient(cfg)}
		cached = client
		probe, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		err := client.Ping(probe).Err()
		cancel()
		if err != nil {
			log.Printf("Redis unavailable at startup, will retry on demand: %v", err)
		} else {
			log.Printf("connected to redis %s (db %d)", cfg.Addr, cfg.DB)
		}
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
