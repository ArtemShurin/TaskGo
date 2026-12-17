package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"ledger/dbtest"
	"ledger/internal/domain"
	"ledger/internal/repository/pg"
	"ledger/internal/service"
)

func TestParallelSpendingTwoReplicas(t *testing.T) {
	t.Setenv("TEST_STRICT", "1")
	ctx, cancel := context.WithTimeout(domain.WithOwner(t.Context(), 42), 10*time.Second)
	defer cancel()
	a := dbtest.NewService(t, nil)
	repo := pg.New(dbtest.Setup(t))
	b := service.New(repo, repo, nil)
	assertErr(t, a.SetBudget(ctx, domain.Budget{Category: "food", Limit: 10}), false)
	start := make(chan struct{})
	results := make(chan error, 40)
	for i := range cap(results) {
		svc := []service.Service{a, b}[i%2]
		go func() {
			<-start
			_, err := svc.AddTransaction(ctx, domain.Transaction{Category: "food", Date: "2026-03-01", Amount: 1})
			results <- err
		}()
	}
	close(start)
	accepted := 0
	for range cap(results) {
		err := <-results
		if err == nil {
			accepted++
		} else if !errors.Is(err, service.ErrBudgetExceeded) {
			t.Error(err)
		}
	}
	rows, err := a.ListTransactions(ctx)
	assertErr(t, err, false)
	v, err := repo.Versions(ctx)
	assertErr(t, err, false)
	if accepted != 10 || len(rows) != 10 || v.Report != 11 || v.Budgets != 1 {
		t.Fatalf("accepted %d stored %d versions %+v", accepted, len(rows), v)
	}
}

func TestCanceledWriteWaitingForOwnerLock(t *testing.T) {
	t.Setenv("TEST_STRICT", "1")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	owner := domain.WithOwner(ctx, 42)
	other := domain.WithOwner(ctx, 43)
	svc := dbtest.NewService(t, nil)
	repo := pg.New(dbtest.Setup(t))
	assertErr(t, svc.SetBudget(owner, domain.Budget{Category: "food", Limit: 10}), false)
	item := domain.Transaction{Category: "food", Date: "2026-03-01", Amount: 10}

	// Hold an uncommitted version change while another replica tries to write.
	rollback := errors.New("roll back holder")
	err := repo.WithExpense(owner, func(domain.ExpenseWriter) error {
		wait, stop := context.WithTimeout(owner, 250*time.Millisecond)
		defer stop()
		_, err := svc.AddTransaction(wait, item)
		if err == nil || !errors.Is(wait.Err(), context.DeadlineExceeded) {
			t.Fatalf("expected canceled lock wait, got %v (context %v)", err, wait.Err())
		}
		if _, err := svc.AddTransaction(other, item); err != nil {
			t.Fatalf("another owner was blocked: %v", err)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	v, err := repo.Versions(owner)
	assertErr(t, err, false)
	rows, err := svc.ListTransactions(owner)
	assertErr(t, err, false)
	if len(rows) != 0 || v.Report != 1 || v.Budgets != 1 {
		t.Fatalf("canceled write persisted: rows=%d versions=%+v", len(rows), v)
	}
	_, err = svc.AddTransaction(owner, item)
	assertErr(t, err, false)
}

type delayedCache struct {
	service.Cache
	ready, release chan struct{}
}

func (c delayedCache) SetJSON(ctx context.Context, k string, v any, ttl time.Duration) error {
	close(c.ready)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.release:
		return c.Cache.SetJSON(ctx, k, v, ttl)
	}
}

func TestLateFillAcrossReplicas(t *testing.T) {
	for _, kind := range []string{"budgets", "reports"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(domain.WithOwner(t.Context(), 17), 5*time.Second)
			defer cancel()
			client := dbtest.SetupCache(t)
			slow := delayedCache{client, make(chan struct{}), make(chan struct{})}
			a := dbtest.NewService(t, slow)
			repo := pg.New(dbtest.Setup(t))
			b := service.New(repo, repo, client)
			budget := domain.Budget{Category: "food", Limit: 100}
			assertErr(t, b.SetBudget(ctx, budget), false)
			tx := domain.Transaction{Category: "food", Amount: 10, Date: "2026-03-01"}
			_, err := b.AddTransaction(ctx, tx)
			assertErr(t, err, false)
			read := func(s service.Service) (float64, error) {
				if kind == "budgets" {
					list, err := s.ListBudgets(ctx)
					if err != nil {
						return 0, err
					}
					return list[0].Limit, nil
				}
				r, err := s.GetReportSummary(ctx, "2026-03-01", "2026-03-31")
				return r.Total, err
			}
			done := make(chan error, 1)
			go func() { _, err := read(a); done <- err }()
			select {
			case <-slow.ready:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			want := 20.0
			if kind == "budgets" {
				budget.Limit = 200
				want = 200
				err = b.SetBudget(ctx, budget)
			} else {
				_, err = b.AddTransaction(ctx, tx)
			}
			assertErr(t, err, false)
			check := func() {
				t.Helper()
				got, err := read(b)
				if err != nil || got != want {
					t.Fatalf("got %v want %v err %v", got, want, err)
				}
			}
			check()
			close(slow.release)
			assertErr(t, <-done, false)
			check()
		})
	}
}
