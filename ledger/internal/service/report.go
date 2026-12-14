package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"ledger/internal/domain"
)

const reportCacheTTL = 30 * time.Second

var ErrInvalidPeriod = errors.New("invalid report period")

func (s *ledger) GetReportSummary(ctx context.Context, from, to string) (domain.ReportSummary, error) {
	fromDate, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return domain.ReportSummary{}, fmt.Errorf("%w: from %q, expected YYYY-MM-DD", ErrInvalidPeriod, from)
	}
	toDate, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return domain.ReportSummary{}, fmt.Errorf("%w: to %q, expected YYYY-MM-DD", ErrInvalidPeriod, to)
	}
	if toDate.Before(fromDate) {
		return domain.ReportSummary{}, fmt.Errorf("%w: from %s is after to %s", ErrInvalidPeriod, from, to)
	}

	key := ReportCacheKey(from, to)
	useCache := s.cache != nil
	if useCache {
		var cached domain.ReportSummary
		hit, err := s.cache.GetJSON(ctx, key, &cached)
		if err != nil {
			log.Printf("cache: %v", err)
			useCache = false
		}
		if hit {
			log.Printf("cache hit: %s", key)
			return cached, nil
		}
		log.Printf("cache miss: %s", key)
	}

	totals, err := s.expenses.CategoryTotals(ctx, from, to)
	if err != nil {
		return domain.ReportSummary{}, err
	}

	report := domain.ReportSummary{From: from, To: to, ByCategory: totals}
	var cents int64
	for _, ct := range totals {
		cents += domain.ToCents(ct.Total)
	}
	report.Total = float64(cents) / 100
	if useCache {
		if err := s.cache.SetJSON(ctx, key, report, reportCacheTTL); err != nil {
			log.Printf("cache: %v", err)
		}
	}
	return report, nil
}

func ReportCacheKey(from, to string) string {
	return "report:summary:" + from + ":" + to
}
