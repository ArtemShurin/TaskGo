package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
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
	DeleteByPattern(context.Context, string) error
	GetJSON(context.Context, string, any) (bool, error)
	SetJSON(context.Context, string, any, time.Duration) error
	Delete(context.Context, ...string) error
}

type ledger struct {
	budgets    domain.BudgetRepository
	expenses   domain.ExpenseRepository
	cache      Cache
	versions   [64]cacheVersion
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
	tx.Category = strings.TrimSpace(tx.Category)
	if err := tx.Validate(); err != nil {
		return domain.Transaction{}, &ValidationError{err}
	}
	release, err := s.lockCategory(ctx, scoped(ctx, tx.Category))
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
		spent, err := s.expenses.SumByCategory(ctx, tx.Category, tx.Date)
		if err != nil {
			return domain.Transaction{}, err
		}
		if domain.ToCents(spent)+domain.ToCents(tx.Amount) > domain.ToCents(b.Limit) {
			return domain.Transaction{}, ErrBudgetExceeded
		}
	}
	created, err := s.expenses.AddTransaction(ctx, tx)
	if err == nil {
		s.invalidate(ctx, false)
	}
	return created, err
}

func (s *ledger) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return s.expenses.ListTransactions(ctx)
}

func (s *ledger) SetBudget(ctx context.Context, b domain.Budget) error {
	b.Category = strings.TrimSpace(b.Category)
	if err := b.Validate(); err != nil {
		return &ValidationError{err}
	}

	release, err := s.lockCategory(ctx, scoped(ctx, b.Category))
	if err != nil {
		return err
	}
	defer release()
	if err := s.budgets.UpsertBudget(ctx, b); err != nil {
		return fmt.Errorf("upsert budget: %w", err)
	}
	s.invalidate(ctx, true)
	return nil
}

func scoped(ctx context.Context, key string) string {
	return fmt.Sprintf("user:%d:%s", domain.Owner(ctx), key)
}

// A slow read must not repopulate Redis after a newer write invalidated it.
// A shared slot can only skip a cache fill, never mix the data of two users.
type cacheVersion struct {
	sync.Mutex
	revision uint64
}

func (s *ledger) version(ctx context.Context) *cacheVersion {
	return &s.versions[uint64(domain.Owner(ctx))%uint64(len(s.versions))]
}

func (v *cacheVersion) snapshot() uint64 {
	v.Lock()
	defer v.Unlock()
	return v.revision
}

func (s *ledger) fill(ctx context.Context, rev uint64, key string, value any, ttl time.Duration) error {
	v := s.version(ctx)
	v.Lock()
	defer v.Unlock()
	if v.revision != rev {
		return nil
	}
	return s.cache.SetJSON(ctx, key, value, ttl)
}

func (s *ledger) invalidate(ctx context.Context, budgets bool) {
	if s.cache == nil {
		return
	}
	v := s.version(ctx)
	v.Lock()
	defer v.Unlock()
	v.revision++
	// The SQL write has already committed. Bound cleanup even if the caller disconnects.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 250*time.Millisecond)
	defer cancel()
	if err := s.cache.DeleteByPattern(ctx, scoped(ctx, "report:summary:*")); err != nil {
		log.Printf("cache: %v", err)
	}
	if !budgets {
		return
	}
	key := scoped(ctx, BudgetsCacheKey)
	if err := s.cache.Delete(ctx, key); err != nil {
		log.Printf("cache: %v", err)
		return
	}
	log.Printf("cache invalidated: %s", key)
}

func (s *ledger) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	key := scoped(ctx, BudgetsCacheKey)
	rev := s.version(ctx).snapshot()
	useCache := s.cache != nil
	if useCache {
		var cached []domain.Budget
		hit, err := s.cache.GetJSON(ctx, key, &cached)
		if err != nil {
			log.Printf("cache: %v", err)
			useCache = false
		} else if hit {
			log.Printf("cache hit: %s", key)
			return cached, nil
		} else {
			log.Printf("cache miss: %s", key)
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
		if err := s.fill(ctx, rev, key, result, budgetsCacheTTL); err != nil {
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
	s.invalidate(ctx, true)
	return nil
}
