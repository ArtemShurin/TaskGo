package service

import (
	"context"
	"errors"
	"sort"
	"sync"
	"sync/atomic"

	"ledger/internal/domain"
)

const MaxWorkers = 64

type ImportError struct {
	Index int
	Err   error
}

type ImportSummary struct {
	Accepted int64
	Rejected int64
	Errors   []ImportError
}

func (s *ledger) ImportTransactions(ctx context.Context, txs []domain.Transaction, workers int) (ImportSummary, error) {
	summary := ImportSummary{Errors: []ImportError{}}
	if workers < 1 || workers > MaxWorkers {
		return summary, errors.New("invalid worker count")
	}
	if len(txs) == 0 || ctx.Err() != nil {
		return summary, ctx.Err()
	}

	// The input is read-only. Jobs carry indexes so results retain their source positions.
	jobs := make(chan int)
	results := make(chan ImportError)
	var collector sync.WaitGroup
	collector.Go(func() {
		for result := range results {
			if result.Err == nil {
				atomic.AddInt64(&summary.Accepted, 1)
			} else {
				atomic.AddInt64(&summary.Rejected, 1)
				summary.Errors = append(summary.Errors, result)
			}
		}
		sort.Slice(summary.Errors, func(i, j int) bool { return summary.Errors[i].Index < summary.Errors[j].Index })
	})

	var pool sync.WaitGroup
	for range min(workers, len(txs)) {
		pool.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case i, ok := <-jobs:
					if !ok || ctx.Err() != nil {
						return
					}
					_, err := s.AddTransaction(ctx, txs[i])
					if err != nil && ctx.Err() != nil {
						return
					}
					// The collector drains results even after cancellation, including committed writes.
					results <- ImportError{Index: i, Err: err}
				}
			}
		})
	}

send:
	for i := range txs {
		select {
		case <-ctx.Done():
			break send
		case jobs <- i:
		}
	}
	close(jobs)
	pool.Wait()
	close(results)
	collector.Wait()
	return summary, ctx.Err()
}
