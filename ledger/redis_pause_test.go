package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"ledger/app"
	"ledger/cache"
	"ledger/dbtest"
	"ledger/internal/domain"
	"ledger/internal/metrics"
)

// CLIENT PAUSE affects every database on a server. Never use TEST_REDIS_ADDR here.
func pauseServer(t *testing.T) *cache.Store {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_PAUSE_ADDR")
	if addr != "" && (addr == os.Getenv("TEST_REDIS_ADDR") || addr == os.Getenv("REDIS_ADDR")) {
		t.Fatal("CLIENT PAUSE needs a separate disposable Redis instance")
	}
	if addr == "" {
		out, err := exec.Command("docker", "run", "--rm", "-d", "-p", "127.0.0.1::6379", "redis:7-alpine").Output()
		if err != nil {
			t.Fatalf("start disposable Redis for CLIENT PAUSE: %v", err)
		}
		id := strings.TrimSpace(string(out))
		t.Cleanup(func() {
			if err := exec.Command("docker", "rm", "-f", id).Run(); err != nil {
				t.Error(err)
			}
		})
		out, err = exec.Command("docker", "port", id, "6379/tcp").Output()
		if err != nil {
			t.Fatal(err)
		}
		addr = strings.TrimSpace(string(out))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	for {
		c, err := cache.Connect(ctx, cache.Config{Addr: addr})
		if err == nil {
			t.Cleanup(func() { c.Close() })
			return c
		}
		if ctx.Err() != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestCacheRecoveryAfterStartupFailure(t *testing.T) {
	t.Setenv("TEST_STRICT", "1")
	dbtest.Reset(t, nil)
	t.Cleanup(func() { dbtest.Reset(t, nil) })
	c := pauseServer(t)
	t.Setenv("DATABASE_URL", dbtest.DSN())
	t.Setenv("REDIS_ADDR", c.Options().Addr)
	t.Setenv("REDIS_DB", "1")
	t.Setenv("REDIS_PASSWORD", "")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	assertErr(t, c.Do(ctx, "CLIENT", "PAUSE", 2000, "ALL").Err(), false)
	svc, closeFn, err := app.Open(ctx)
	assertErr(t, err, false)
	defer closeFn()
	assertErr(t, svc.SetBudget(ctx, domain.Budget{Category: "food", Limit: 100}), false)
	before := metrics.Errors.Load()
	assertBudgetCount(t, svc, 1)
	if metrics.Errors.Load() != before+1 {
		t.Fatal("expected PostgreSQL fallback during Redis startup failure")
	}
	hits := metrics.Budgets.Hits.Load()
	for metrics.Budgets.Hits.Load() == hits {
		select {
		case <-ctx.Done():
			t.Fatal("cache did not recover on the same Ledger instance")
		case <-time.After(100 * time.Millisecond):
			assertBudgetCount(t, svc, 1)
		}
	}
}

func TestRedisPause(t *testing.T) {
	c := pauseServer(t)
	svc := dbtest.NewService(t, c)
	ctx := t.Context()
	assertErr(t, svc.SetBudget(ctx, domain.Budget{Category: "food", Limit: 50}), false)
	addTransactions(t, svc, domain.Transaction{Amount: 12, Category: "food", Date: "2026-03-01"})
	before := metrics.Errors.Load()
	if err := c.Do(ctx, "CLIENT", "PAUSE", 1500, "ALL").Err(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	report, err := svc.GetReportSummary(ctx, "2026-03-01", "2026-03-31")
	assertErr(t, err, false)
	assertBudgetCount(t, svc, 1)
	if elapsed := time.Since(start); elapsed > time.Second || report.Total != 12 || metrics.Errors.Load() != before+1 {
		t.Fatalf("fallback took %s, total=%v errors=%d", elapsed, report.Total, metrics.Errors.Load()-before)
	}
	time.Sleep(time.Until(start.Add(1800 * time.Millisecond)))
	hits := metrics.Budgets.Hits.Load()
	assertBudgetCount(t, svc, 1)
	assertBudgetCount(t, svc, 1)
	if metrics.Budgets.Hits.Load() != hits+1 {
		t.Fatal("cache did not recover")
	}
}
