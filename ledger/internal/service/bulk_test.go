package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"ledger/internal/domain"
)

func bulkTx(category string) domain.Transaction {
	return domain.Transaction{Category: category, Amount: 0.01, Date: "2025-03-01"}
}

func TestImportSharedBudget(t *testing.T) {
	repo := &testRepository{}
	svc := New(repo, repo, nil)
	txs := make([]domain.Transaction, 100)
	for i := range txs {
		txs[i] = bulkTx("food")
	}
	var group sync.WaitGroup
	var singleErr error
	group.Go(func() { _, singleErr = svc.AddTransaction(t.Context(), bulkTx("food")) })
	got, err := svc.ImportTransactions(t.Context(), txs, 16)
	group.Wait()
	if err != nil || repo.inserts != 30 || got.Accepted+got.Rejected != 100 || len(got.Errors) != int(got.Rejected) {
		t.Fatalf("inserts=%d summary=%+v err=%v", repo.inserts, got, err)
	}
	if singleErr != nil && !errors.Is(singleErr, ErrBudgetExceeded) {
		t.Fatal(singleErr)
	}
	if singleErr == nil && got.Accepted != 29 || singleErr != nil && got.Accepted != 30 {
		t.Fatal(got.Accepted, singleErr)
	}
	prev := -1
	for _, item := range got.Errors {
		if item.Index <= prev || item.Index >= len(txs) || !errors.Is(item.Err, ErrBudgetExceeded) {
			t.Fatalf("bad rejection: %+v", item)
		}
		prev = item.Index
	}
}

type bulkRepo struct {
	testRepository
	insert func(context.Context, domain.Transaction) (domain.Transaction, error)
}

func (r *bulkRepo) WithExpense(ctx context.Context, fn func(domain.ExpenseWriter) error) error {
	return fn(r)
}

func (r *bulkRepo) AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	return r.insert(ctx, tx)
}

func TestImportWorkerLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &bulkRepo{insert: func(_ context.Context, tx domain.Transaction) (domain.Transaction, error) {
			time.Sleep(time.Second)
			return tx, nil
		}}
		svc := New(repo, repo, nil)
		start := time.Now()
		got, err := svc.ImportTransactions(t.Context(), []domain.Transaction{bulkTx("a"), bulkTx("b"), bulkTx("c"), bulkTx("d")}, 2)
		if err != nil || got.Accepted != 4 || time.Since(start) != 2*time.Second {
			t.Fatalf("summary=%+v err=%v elapsed=%v", got, err, time.Since(start))
		}
	})
}

func TestImportPartialOnTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		repo := &bulkRepo{insert: func(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
			if tx.Category == "fast" {
				return tx, nil
			}
			<-ctx.Done()
			return domain.Transaction{}, ctx.Err()
		}}
		svc := New(repo, repo, nil)
		got, err := svc.ImportTransactions(ctx, []domain.Transaction{bulkTx("fast"), {}, bulkTx("slow"), bulkTx("slow"), bulkTx("slow")}, 2)
		if !errors.Is(err, context.DeadlineExceeded) || got.Accepted != 1 || got.Rejected != 1 || len(got.Errors) != 1 || got.Errors[0].Index != 1 {
			t.Fatalf("summary=%+v err=%v", got, err)
		}

	})
}

func TestImportCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := New(nil, nil, nil).ImportTransactions(ctx, []domain.Transaction{bulkTx("a")}, 1)
	if !errors.Is(err, context.Canceled) || got.Accepted+got.Rejected != 0 {
		t.Fatalf("summary=%+v err=%v", got, err)
	}
}
