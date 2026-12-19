package main

import (
	"context"
	"testing"
	"time"

	"ledger/dbtest"
	"ledger/internal/domain"
	"ledger/internal/metrics"
)

func TestCacheTTLExpiryAndRefill(t *testing.T) {
	client := dbtest.SetupCache(t)
	svc := dbtest.NewService(t, client)
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	assertErr(t, svc.SetBudget(ctx, domain.Budget{Category: "food", Limit: 100}), false)
	addTransactions(t, svc, domain.Transaction{Category: "food", Amount: 25, Date: "2026-03-01"})

	budgets := "user:0:v1:budgets:all"
	report := "user:0:v2:report:summary:2026-03-01:2026-03-31"
	read := func() {
		t.Helper()
		list, err := svc.ListBudgets(ctx)
		assertErr(t, err, false)
		summary, err := svc.GetReportSummary(ctx, "2026-03-01", "2026-03-31")
		assertErr(t, err, false)
		if len(list) != 1 || list[0].Limit != 100 || summary.Total != 25 {
			t.Fatalf("budgets=%v report=%+v", list, summary)
		}
	}
	checkFill := func() {
		t.Helper()
		bm, rm := metrics.Budgets.Misses.Load(), metrics.Reports.Misses.Load()
		bh, rh := metrics.Budgets.Hits.Load(), metrics.Reports.Hits.Load()
		read()
		if metrics.Budgets.Misses.Load() != bm+1 || metrics.Reports.Misses.Load() != rm+1 {
			t.Fatal("expected both reads to miss")
		}
		for key, ttl := range map[string]time.Duration{budgets: 20 * time.Second, report: 30 * time.Second} {
			left, err := client.PTTL(ctx, key).Result()
			if err != nil || left <= ttl-5*time.Second || left > ttl {
				t.Fatalf("%s: expected fresh TTL near %s, got %s (%v)", key, ttl, left, err)
			}
		}
		read()
		if metrics.Budgets.Hits.Load() != bh+1 || metrics.Reports.Hits.Load() != rh+1 {
			t.Fatal("expected both reads to hit")
		}
	}
	checkFill()
	// Observe natural expiration without DEL, EXPIRE or a version change.
	for _, key := range []string{budgets, report} {
		for {
			left, err := client.PTTL(ctx, key).Result()
			assertErr(t, err, false)
			if left == -2 { // go-redis represents a missing key as -2 ns.
				break
			}
			if left < 0 {
				t.Fatalf("key %s lost its TTL", key)
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(left + 20*time.Millisecond):
			}
		}
	}
	checkFill()
}
