package app

import (
	"context"
	"fmt"
	"log"

	"ledger/cache"
	"ledger/db"
	"ledger/internal/domain"
	"ledger/internal/repository/pg"
	"ledger/internal/service"
)

// Public types shared by the Ledger CLI and the separate Gateway module.
type (
	Service         = service.Service
	ImportSummary   = service.ImportSummary
	ImportError     = service.ImportError
	Transaction     = domain.Transaction
	Budget          = domain.Budget
	ReportSummary   = domain.ReportSummary
	ValidationError = service.ValidationError
)

const MaxWorkers = service.MaxWorkers
const BudgetPeriod = service.BudgetPeriod

var (
	ErrBudgetExceeded = service.ErrBudgetExceeded
	ErrInvalidPeriod  = service.ErrInvalidPeriod
)

func Open(ctx context.Context) (Service, func(), error) {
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
