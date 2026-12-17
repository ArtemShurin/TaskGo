package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"ledger/cache"
	"ledger/db"
	"ledger/dbtest"
	"ledger/internal/domain"
	"ledger/internal/service"
)

func TestReportSummary(t *testing.T) {
	ctx := context.Background()

	t.Run("aggregates by category within period", func(t *testing.T) {
		svc := dbtest.NewService(t, nil)
		addTransactions(t, svc,
			domain.Transaction{Amount: 100.10, Category: "еда", Date: "2025-08-31"},
			domain.Transaction{Amount: 450, Category: "еда", Date: "2025-09-01"},
			domain.Transaction{Amount: 0.20, Category: "еда", Date: "2025-09-15"},
			domain.Transaction{Amount: 300, Category: "такси", Date: "2025-09-30"},
			domain.Transaction{Amount: 999, Category: "такси", Date: "2025-10-01"},
		)

		got, err := svc.GetReportSummary(ctx, "2025-09-01", "2025-09-30")
		assertErr(t, err, false)

		want := domain.ReportSummary{
			From:  "2025-09-01",
			To:    "2025-09-30",
			Total: 750.20,
			ByCategory: []domain.CategoryTotal{
				{Category: "еда", Total: 450.20},
				{Category: "такси", Total: 300},
			},
		}
		assertReport(t, got, want)
	})

	t.Run("empty period", func(t *testing.T) {
		svc := dbtest.NewService(t, nil)

		got, err := svc.GetReportSummary(ctx, "2025-01-01", "2025-01-31")
		assertErr(t, err, false)
		assertReport(t, got, domain.ReportSummary{From: "2025-01-01", To: "2025-01-31", ByCategory: []domain.CategoryTotal{}})
	})

	t.Run("single day", func(t *testing.T) {
		svc := dbtest.NewService(t, nil)
		addTransactions(t, svc, domain.Transaction{Amount: 50, Category: "кофе", Date: "2025-09-10"})

		got, err := svc.GetReportSummary(ctx, "2025-09-10", "2025-09-10")
		assertErr(t, err, false)
		if got.Total != 50 {
			t.Fatalf("got total %v, want 50", got.Total)
		}
	})

	invalid := []struct {
		name     string
		from, to string
	}{
		{"bad from", "01.09.2025", "2025-09-30"},
		{"bad to", "2025-09-01", ""},
		{"from after to", "2025-09-30", "2025-09-01"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := service.New(nil, nil, nil).GetReportSummary(ctx, tc.from, tc.to)
			if !errors.Is(err, service.ErrInvalidPeriod) {
				t.Fatalf("got error %v, want %v", err, service.ErrInvalidPeriod)
			}
		})
	}
}

func TestReportCache(t *testing.T) {
	ctx := context.Background()
	from, to := "2025-09-01", "2025-09-30"
	key := "user:0:v1:" + service.ReportCacheKey(from, to)

	client := dbtest.SetupCache(t)
	svc := dbtest.NewService(t, client)
	addTransactions(t, svc, domain.Transaction{Amount: 100, Category: "еда", Date: "2025-09-10"})

	t.Run("miss stores result with TTL", func(t *testing.T) {
		got, err := svc.GetReportSummary(ctx, from, to)
		assertErr(t, err, false)
		if got.Total != 100 {
			t.Fatalf("got total %v, want 100", got.Total)
		}

		if key != "user:0:v1:report:summary:2025-09-01:2025-09-30" {
			t.Fatalf("unexpected cache key %q", key)
		}
		ttl, err := client.TTL(ctx, key).Result()
		assertErr(t, err, false)
		if ttl <= 0 || ttl > 30*time.Second {
			t.Fatalf("got TTL %v, want (0, 30s]", ttl)
		}
	})

	t.Run("hit returns cached value", func(t *testing.T) {

		got, err := svc.GetReportSummary(ctx, from, to)
		assertErr(t, err, false)
		if got.Total != 100 {
			t.Fatalf("got total %v, want cached 100 ", got.Total)
		}
	})

	t.Run("after write reads database again", func(t *testing.T) {
		addTransactions(t, svc, domain.Transaction{Amount: 50, Category: "еда", Date: "2025-09-11"})
		if client.Exists(ctx, key).Val() != 1 {
			t.Fatal("old key should expire by TTL")
		}

		got, err := svc.GetReportSummary(ctx, from, to)
		assertErr(t, err, false)
		if client.Exists(ctx, "user:0:v2:"+service.ReportCacheKey(from, to)).Val() != 1 {
			t.Fatal("missing updated version")
		}
		if got.Total != 150 {
			t.Fatalf("got total %v, want 150", got.Total)
		}
	})

	t.Run("reset clears report cache", func(t *testing.T) {
		dbtest.Reset(t, client)
		n, err := client.Exists(ctx, key).Result()
		assertErr(t, err, false)
		if n != 0 {
			t.Fatalf("report cache key still exists after Reset")
		}
	})
}

func TestBudgetsCache(t *testing.T) {
	ctx := context.Background()

	client := dbtest.SetupCache(t)
	svc := dbtest.NewService(t, client)
	assertErr(t, svc.SetBudget(t.Context(), domain.Budget{Category: "еда", Limit: 5000}), false)

	t.Run("list fills cache", func(t *testing.T) {
		assertBudgetCount(t, svc, 1)

		ttl, err := client.TTL(ctx, "user:0:v1:"+service.BudgetsCacheKey).Result()
		assertErr(t, err, false)
		if ttl <= 0 || ttl > 20*time.Second {
			t.Fatalf("got TTL %v, want (0, 20s]", ttl)
		}
	})

	t.Run("served from cache", func(t *testing.T) {
		_, err := client.Set(ctx, "user:0:v1:"+service.BudgetsCacheKey,
			`[{"category":"из-кеша","limit":1,"period":"month"}]`, time.Minute).Result()
		assertErr(t, err, false)

		got, err := svc.ListBudgets(t.Context())
		assertErr(t, err, false)
		if len(got) != 1 || got[0].Category != "из-кеша" {
			t.Fatalf("got %+v, want value from cache", got)
		}
	})

	t.Run("set budget invalidates cache", func(t *testing.T) {
		assertErr(t, svc.SetBudget(t.Context(), domain.Budget{Category: "кино", Limit: 1000}), false)

		got, err := svc.ListBudgets(t.Context())
		assertErr(t, err, false)
		if len(got) != 2 || got[0].Category != "еда" || got[1].Category != "кино" {
			t.Fatalf("got %+v, want fresh budgets еда and кино", got)
		}
	})
}

func TestCacheUnavailableFallsBackToDatabase(t *testing.T) {
	client := &cache.Store{Client: cache.NewClient(cache.Config{Addr: "127.0.0.1:1"})}
	t.Cleanup(func() { client.Close() })
	svc := dbtest.NewService(t, client)

	assertErr(t, svc.SetBudget(t.Context(), domain.Budget{Category: "еда", Limit: 5000}), false)
	addTransactions(t, svc, domain.Transaction{Amount: 100, Category: "еда", Date: "2025-09-10"})

	start := time.Now()
	assertBudgetCount(t, svc, 1)
	got, err := svc.GetReportSummary(context.Background(), "2025-09-01", "2025-09-30")
	assertErr(t, err, false)
	if got.Total != 100 {
		t.Fatalf("got total %v, want 100", got.Total)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("fallback to database took %s, want under 1s", elapsed)
	}
}

func TestConnectionPool(t *testing.T) {
	stats := dbtest.Setup(t).Stats()
	if stats.MaxOpenConnections != db.MaxOpenConns || db.MaxOpenConns != 10 {
		t.Fatalf("got MaxOpenConnections %d, want 10", stats.MaxOpenConnections)
	}
}

func addTransactions(t *testing.T, svc service.Service, txs ...domain.Transaction) {
	t.Helper()
	for _, tx := range txs {
		if _, err := svc.AddTransaction(t.Context(), tx); err != nil {
			t.Fatalf("add transaction %+v: %v", tx, err)
		}
	}
}

func assertReport(t *testing.T, got, want domain.ReportSummary) {
	t.Helper()
	if got.From != want.From || got.To != want.To || got.Total != want.Total || len(got.ByCategory) != len(want.ByCategory) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want.ByCategory {
		if got.ByCategory[i] != want.ByCategory[i] {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}
