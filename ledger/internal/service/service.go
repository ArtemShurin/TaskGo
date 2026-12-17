package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"time"

	"ledger/internal/domain"
)

type Service interface {
	HistoryPage(context.Context, string, int64) ([]domain.Transaction, error)
	ImportCSV(context.Context, []byte) (ImportSummary, error)
	ExportCSV(context.Context) ([]byte, error)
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
}

type ledger struct {
	budgets    domain.BudgetRepository
	expenses   domain.ExpenseRepository
	cache      Cache
	retryAfter atomic.Int64
}

func New(b domain.BudgetRepository, e domain.ExpenseRepository, c Cache) Service {
	return &ledger{budgets: b, expenses: e, cache: c}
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
	tx.Category = strings.TrimSpace(tx.Category)
	if err := tx.Validate(); err != nil {
		return domain.Transaction{}, &ValidationError{err}
	}
	var created domain.Transaction
	err := s.expenses.WithExpense(ctx, func(w domain.ExpenseWriter) error {
		b, found, err := w.BudgetByCategory(ctx, tx.Category)
		if err != nil {
			return err
		}
		if found {
			spent, err := w.SumByCategory(ctx, tx.Category, tx.Date)
			if err != nil {
				return err
			}
			if domain.ToCents(spent)+domain.ToCents(tx.Amount) > domain.ToCents(b.Limit) {
				return ErrBudgetExceeded
			}
		}
		created, err = w.AddTransaction(ctx, tx)
		return err
	})
	if err != nil {
		return domain.Transaction{}, err
	}
	return created, nil
}

func (s *ledger) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return s.expenses.ListTransactions(ctx)
}

func (s *ledger) SetBudget(ctx context.Context, b domain.Budget) error {
	b.Category = strings.TrimSpace(b.Category)
	if err := b.Validate(); err != nil {
		return &ValidationError{err}
	}

	if err := s.budgets.UpsertBudget(ctx, b); err != nil {
		return fmt.Errorf("upsert budget: %w", err)
	}
	return nil
}

func (s *ledger) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	var cached []domain.Budget
	key, hit := s.lookup(ctx, BudgetsCacheKey, &cached)
	if hit {
		return cached, ctx.Err()
	}
	result, err := s.budgets.ListBudgets(ctx)
	if err != nil {
		return nil, err
	}

	for i := range result {
		result[i].Period = BudgetPeriod
	}
	s.fill(ctx, key, result, budgetsCacheTTL)
	return result, ctx.Err()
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

	for i := range list {
		b := &list[i]
		b.Category = strings.TrimSpace(b.Category)
		if err := b.Validate(); err != nil {
			return fmt.Errorf("invalid budget %q: %w", b.Category, err)
		}
	}

	if err := s.budgets.UpsertBudgets(ctx, list); err != nil {
		return err
	}
	return nil
}
