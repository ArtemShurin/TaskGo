package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"ledger/internal/domain"
)

type reportRepo struct {
	domain.ExpenseRepository
	sum func(context.Context, string) (float64, error)
}

func (r reportRepo) Categories(ctx context.Context, from, to string) ([]string, error) {
	return []string{"a", "b"}, ctx.Err()
}

func (r reportRepo) SumForPeriod(ctx context.Context, category, from, to string) (float64, error) {
	return r.sum(ctx, category)
}

func TestReportParallel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		repo := reportRepo{sum: func(ctx context.Context, category string) (float64, error) {
			time.Sleep(500 * time.Millisecond)
			if category == "a" {
				return 0.1, nil
			}
			return 0.2, nil
		}}
		report, err := New(nil, repo, nil).GetReportSummary(t.Context(), "2025-01-01", "2025-01-31")
		if err != nil || report.Total != 0.3 || len(report.ByCategory) != 2 || report.ByCategory[0].Category != "a" || report.ByCategory[1].Total != 0.2 {
			t.Fatalf("report=%+v err=%v", report, err)
		}
		if elapsed := time.Since(start); elapsed != 500*time.Millisecond {
			t.Fatalf("expected parallel sums, took %v", elapsed)
		}
	})
}

func TestReportStopsWorkers(t *testing.T) {
	for _, fail := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			var stopped atomic.Int32
			expected := error(context.DeadlineExceeded)
			if fail {
				expected = errors.New("sum failed")
			}
			repo := reportRepo{sum: func(ctx context.Context, category string) (float64, error) {
				defer stopped.Add(1)
				if fail && category == "a" {
					time.Sleep(time.Millisecond)
					return 0, expected
				}
				<-ctx.Done()
				return 0, ctx.Err()
			}}
			report, err := New(nil, repo, nil).GetReportSummary(ctx, "2025-01-01", "2025-01-31")
			if !errors.Is(err, expected) || stopped.Load() != 2 || report.ByCategory != nil {
				t.Fatalf("err=%v stopped=%d report=%+v", err, stopped.Load(), report)
			}
		})
	}
}
