package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sync"
	"time"

	"ledger/internal/domain"
)

const reportCacheTTL = 30 * time.Second

var ErrInvalidPeriod = errors.New("invalid report period")

func (s *ledger) GetReportSummary(ctx context.Context, from, to string) (domain.ReportSummary, error) {
	if err := ctx.Err(); err != nil {
		return domain.ReportSummary{}, err
	}
	fromDate, err := time.Parse(time.DateOnly, from)
	if err != nil || fromDate.Year() < 1 {
		return domain.ReportSummary{}, fmt.Errorf("%w: from %q, expected YYYY-MM-DD", ErrInvalidPeriod, from)
	}
	toDate, err := time.Parse(time.DateOnly, to)
	if err != nil || toDate.Year() < 1 {
		return domain.ReportSummary{}, fmt.Errorf("%w: to %q, expected YYYY-MM-DD", ErrInvalidPeriod, to)
	}
	if toDate.Before(fromDate) {
		return domain.ReportSummary{}, fmt.Errorf("%w: from %s is after to %s", ErrInvalidPeriod, from, to)
	}

	key := scoped(ctx, ReportCacheKey(from, to))
	rev := s.version(ctx).snapshot()
	useCache := s.cache != nil
	if useCache {
		var cached domain.ReportSummary
		hit, err := s.cache.GetJSON(ctx, key, &cached)
		if err != nil {
			log.Printf("cache: %v", err)
			useCache = false
		}
		if ctx.Err() != nil {
			return domain.ReportSummary{}, ctx.Err()
		}
		if hit {
			log.Printf("cache hit: %s", key)
			return cached, nil
		}
		if useCache {
			log.Printf("cache miss: %s", key)
		}
	}

	totals, err := s.calculateTotals(ctx, from, to)
	if err != nil {
		return domain.ReportSummary{}, err
	}

	if s.budgets != nil {
		budgets, err := s.budgets.ListBudgets(ctx)
		if err != nil {
			return domain.ReportSummary{}, err
		}
		months := 1 + 12*(toDate.Year()-fromDate.Year()) + int(toDate.Month()-fromDate.Month())
		limits := make(map[string]float64, len(budgets))
		for _, b := range budgets {
			limits[b.Category] = float64(domain.ToCents(b.Limit)) * float64(months) / 100
		}
		for i, ct := range totals {
			if limit := limits[ct.Category]; limit > 0 {
				pct := math.Round(ct.Total/limit*10000) / 100
				totals[i].BudgetLimit = &limit
				totals[i].BudgetPercent = &pct
			}
		}
	}
	report := domain.ReportSummary{From: from, To: to, ByCategory: totals}
	var cents int64
	for _, ct := range totals {
		cents += domain.ToCents(ct.Total)
	}
	report.Total = float64(cents) / 100
	if useCache {
		if err := s.fill(ctx, rev, key, report, reportCacheTTL); err != nil {
			log.Printf("cache: %v", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return domain.ReportSummary{}, err
	}
	return report, nil
}

func ReportCacheKey(from, to string) string {
	return "report:summary:" + from + ":" + to
}

func (s *ledger) calculateTotals(ctx context.Context, from, to string) ([]domain.CategoryTotal, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	var heartbeat sync.WaitGroup
	heartbeat.Go(func() {
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				log.Print("report: calculation in progress")
			}
		}
	})
	defer func() {
		cause := context.Cause(ctx)
		cancel(nil)
		heartbeat.Wait()
		if cause != nil {
			log.Printf("report: calculation stopped: %v; heartbeat stopped", cause)
		} else {
			log.Print("report: calculation complete; heartbeat stopped")
		}
	}()

	categories, err := s.expenses.Categories(ctx, from, to)
	if err != nil {
		cancel(err)
		return nil, context.Cause(ctx)
	}
	totals := make([]domain.CategoryTotal, len(categories))
	var workers sync.WaitGroup
	// Each worker owns a separate slot. Read the slice only after Wait.
	for i, category := range categories {
		if ctx.Err() != nil {
			break
		}
		workers.Go(func() {
			if ctx.Err() != nil {
				return
			}
			amount, err := s.expenses.SumForPeriod(ctx, category, from, to)
			if err != nil {
				cancel(err)
				return
			}
			totals[i] = domain.CategoryTotal{Category: category, Total: amount}
		})
	}
	workers.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return totals, nil
}
