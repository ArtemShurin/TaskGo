package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"ledger/internal/domain"
)

type testRepository struct {
	domain.BudgetRepository
	domain.ExpenseRepository
	mu      sync.Mutex
	spent   float64
	inserts int
}

func (r *testRepository) BudgetByCategory(_ context.Context, category string) (domain.Budget, bool, error) {
	return domain.Budget{Category: category, Limit: 0.30}, category == "food", nil
}

func (r *testRepository) SumByCategory(context.Context, string, string) (float64, error) {
	return r.spent, nil
}

func (r *testRepository) AddTransaction(_ context.Context, tx domain.Transaction) (domain.Transaction, error) {
	r.inserts++
	r.spent += tx.Amount
	tx.ID = r.inserts
	return tx, nil
}

func (r *testRepository) WithExpense(ctx context.Context, fn func(domain.ExpenseWriter) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return fn(r)
}

func TestBudgetRule(t *testing.T) {
	repo := &testRepository{spent: 0.1}
	svc := New(repo, repo, nil)
	tx := domain.Transaction{Amount: 0.2, Category: "food", Date: "2025-09-10"}
	if _, err := svc.AddTransaction(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	tx.Category = "  food "
	if _, err := svc.AddTransaction(t.Context(), tx); !errors.Is(err, ErrBudgetExceeded) || repo.inserts != 1 {
		t.Fatalf("exceeded budget: err=%v inserts=%d", err, repo.inserts)
	}
	tx.Category = "other"
	if _, err := svc.AddTransaction(t.Context(), tx); err != nil || repo.inserts != 2 {
		t.Fatalf("no budget: err=%v inserts=%d", err, repo.inserts)
	}
}

func TestValidationBeforeStorage(t *testing.T) {
	svc := New(nil, nil, nil)
	var invalid *ValidationError
	if _, err := svc.AddTransaction(t.Context(), domain.Transaction{}); !errors.As(err, &invalid) {
		t.Fatalf("transaction: %v", err)
	}
	if err := svc.SetBudget(t.Context(), domain.Budget{}); !errors.As(err, &invalid) {
		t.Fatalf("budget: %v", err)
	}
}
