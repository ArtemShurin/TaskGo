package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"time"

	"ledger/internal/domain"
)

type Service interface {
	SetBudget(context.Context, domain.Budget) error
	ListBudgets(context.Context) ([]domain.Budget, error)
	AddTransaction(context.Context, domain.Transaction) (domain.Transaction, error)
	ImportTransactions(context.Context, []domain.Transaction, int) (ImportSummary, error)
	ListTransactions(context.Context) ([]domain.Transaction, error)
	GetReportSummary(ctx context.Context, from, to string) (domain.ReportSummary, error)
	LoadBudgets(context.Context, io.Reader) error
}

type Cache interface {
	GetJSON(context.Context, string, any) (bool, error)
	SetJSON(context.Context, string, any, time.Duration) error
	Delete(context.Context, ...string) error
}

type ledger struct {
	budgets    domain.BudgetRepository
	expenses   domain.ExpenseRepository
	cache      Cache
	categoryMu sync.Mutex
	categories map[string]*categoryLock
}

func New(b domain.BudgetRepository, e domain.ExpenseRepository, c Cache) Service {
	return &ledger{budgets: b, expenses: e, cache: c, categories: make(map[string]*categoryLock)}
}

type ValidationError struct{ Err error }

func (e *ValidationError) Error() string { return e.Err.Error() }

func (e *ValidationError) Unwrap() error { return e.Err }

var ErrBudgetExceeded = errors.New("budget exceeded")

const (
	BudgetPeriod    = "month"
	BudgetsCacheKey = "budgets:all"
	budgetsCacheTTL = 20 * time.Second
)

func (s *ledger) AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	if err := tx.Validate(); err != nil {
		return domain.Transaction{}, &ValidationError{err}
	}
	release, err := s.lockCategory(ctx, tx.Category)
	if err != nil {
		return domain.Transaction{}, err
	}
	defer release()
	if err := ctx.Err(); err != nil {
		return domain.Transaction{}, err
	}
	b, found, err := s.budgets.BudgetByCategory(ctx, tx.Category)
	if err != nil {
		return domain.Transaction{}, err
	}
	if found {
		spent, err := s.expenses.SumByCategory(ctx, tx.Category)
		if err != nil {
			return domain.Transaction{}, err
		}
		if domain.ToCents(spent)+domain.ToCents(tx.Amount) > domain.ToCents(b.Limit) {
			return domain.Transaction{}, ErrBudgetExceeded
		}
	}
	return s.expenses.AddTransaction(ctx, tx)
}

func (s *ledger) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return s.expenses.ListTransactions(ctx)
}

func (s *ledger) SetBudget(ctx context.Context, b domain.Budget) error {
	if err := b.Validate(); err != nil {
		return &ValidationError{err}
	}

	if err := s.budgets.UpsertBudget(ctx, b); err != nil {
		return fmt.Errorf("upsert budget: %w", err)
	}
	s.invalidateBudgets(ctx)
	return nil
}

func (s *ledger) invalidateBudgets(ctx context.Context) {
	if s.cache == nil {
		return
	}
	if err := s.cache.Delete(ctx, BudgetsCacheKey); err != nil {
		log.Printf("cache: %v", err)
	}
}

func (s *ledger) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	useCache := s.cache != nil
	if useCache {
		var cached []domain.Budget
		hit, err := s.cache.GetJSON(ctx, BudgetsCacheKey, &cached)
		if err != nil {
			log.Printf("cache: %v", err)
			useCache = false
		}
		if hit {
			return cached, nil
		}
	}

	result, err := s.budgets.ListBudgets(ctx)
	if err != nil {
		return nil, err
	}

	for i := range result {
		result[i].Period = BudgetPeriod
	}
	if useCache {
		if err := s.cache.SetJSON(ctx, BudgetsCacheKey, result, budgetsCacheTTL); err != nil {
			log.Printf("cache: %v", err)
		}
	}
	return result, nil
}

func (s *ledger) LoadBudgets(ctx context.Context, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("failed to read budgets: %w", err)
	}

	var list []domain.Budget
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf("failed to parse budgets JSON: %w", err)
	}

	for _, b := range list {
		if err := b.Validate(); err != nil {
			return fmt.Errorf("invalid budget %q: %w", b.Category, err)
		}
	}

	if err := s.budgets.UpsertBudgets(ctx, list); err != nil {
		return err
	}
	s.invalidateBudgets(ctx)
	return nil
}
