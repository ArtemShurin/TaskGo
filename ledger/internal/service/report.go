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

	var cached domain.ReportSummary
	key, hit := s.lookup(ctx, ReportCacheKey(from, to), &cached)
	if hit {
		return cached, ctx.Err()
	}
	months := 1 + 12*(toDate.Year()-fromDate.Year()) + int(toDate.Month()-fromDate.Month())
	totals, err := s.calculateTotals(ctx, from, to, months)
	if err != nil {
		return domain.ReportSummary{}, err
	}
	report := domain.ReportSummary{From: from, To: to, ByCategory: totals}
	var cents int64
	for _, ct := range totals {
		cents += domain.ToCents(ct.Total)
	}
	report.Total = float64(cents) / 100
	s.fill(ctx, key, report, reportCacheTTL)
	if err := ctx.Err(); err != nil {
		return domain.ReportSummary{}, err
	}
	return report, nil
}

func ReportCacheKey(from, to string) string {
	return "report:summary:" + from + ":" + to
}

func (s *ledger) calculateTotals(ctx context.Context, from, to string, months int) ([]domain.CategoryTotal, error) {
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

	totals, err := s.expenses.ReportSnapshot(ctx, from, to)
	if err != nil {
		cancel(err)
		return nil, context.Cause(ctx)
	}
	var workers sync.WaitGroup
	for i := range totals {
		if ctx.Err() != nil {
			break
		}
		workers.Go(func() {
			item := &totals[i]
			if ctx.Err() != nil || item.BudgetLimit == nil {
				return
			}
			limit := float64(domain.ToCents(*item.BudgetLimit)) * float64(months) / 100
			pct := math.Round(item.Total/limit*10000) / 100
			item.BudgetLimit = &limit
			item.BudgetPercent = &pct
		})
	}
	workers.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return totals, nil
}
