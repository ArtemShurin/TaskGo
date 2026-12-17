package service

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"ledger/internal/domain"
)

type reportRepo struct {
	domain.ExpenseRepository
	load func(context.Context) ([]domain.CategoryTotal, error)
}

func (r reportRepo) ReportSnapshot(ctx context.Context, from, to string) ([]domain.CategoryTotal, error) {
	return r.load(ctx)
}

func TestReportSnapshot(t *testing.T) {
	limit := 1.0
	repo := reportRepo{load: func(context.Context) ([]domain.CategoryTotal, error) {
		return []domain.CategoryTotal{{Category: "a", Total: 0.1, BudgetLimit: &limit}, {Category: "b", Total: 0.2}}, nil
	}}
	got, err := New(nil, repo, nil).GetReportSummary(t.Context(), "2025-01-01", "2025-02-28")
	if err != nil || got.Total != 0.3 || len(got.ByCategory) != 2 || *got.ByCategory[0].BudgetLimit != 2 || *got.ByCategory[0].BudgetPercent != 5 || got.ByCategory[1].BudgetPercent != nil {
		t.Fatalf("report=%+v err=%v", got, err)
	}
}

func TestReportStopsOnTimeoutOrError(t *testing.T) {
	for _, fail := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			expected := error(context.DeadlineExceeded)
			if fail {
				expected = errors.New("report failed")
			}
			repo := reportRepo{load: func(ctx context.Context) ([]domain.CategoryTotal, error) {
				if fail {
					return nil, expected
				}
				<-ctx.Done()
				return nil, ctx.Err()
			}}
			got, err := New(nil, repo, nil).GetReportSummary(ctx, "2025-01-01", "2025-01-31")
			if !errors.Is(err, expected) || got.ByCategory != nil {
				t.Fatalf("err=%v report=%+v", err, got)
			}
		})
	}
}
