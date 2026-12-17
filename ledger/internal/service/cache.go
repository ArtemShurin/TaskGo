package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"ledger/internal/domain"
	"ledger/internal/metrics"
)

// An empty key disables the fill for this request, including after a failed GET.
func (s *ledger) lookup(ctx context.Context, suffix string, dst any) (string, bool) {
	if s.cache == nil || time.Now().UnixNano() < s.retryAfter.Load() {
		return "", false
	}
	v, err := s.budgets.Versions(ctx)
	if err != nil {
		log.Printf("cache version: %v", err)
		return "", false
	}
	version, counters := v.Report, &metrics.Reports
	if suffix == BudgetsCacheKey {
		version, counters = v.Budgets, &metrics.Budgets
	}
	key := fmt.Sprintf("user:%d:v%d:%s", domain.Owner(ctx), version, suffix)
	hit, err := s.cache.GetJSON(ctx, key, dst)
	if err != nil {
		s.cacheError(ctx, err)
		return "", false
	}
	if hit {
		counters.Hits.Add(1)
		log.Printf("cache hit: %s", key)
	} else {
		counters.Misses.Add(1)
		log.Printf("cache miss: %s", key)
	}
	return key, hit
}

func (s *ledger) fill(ctx context.Context, key string, value any, ttl time.Duration) {
	if key == "" || time.Now().UnixNano() < s.retryAfter.Load() {
		return
	}
	if err := s.cache.SetJSON(ctx, key, value, ttl); err != nil {
		s.cacheError(ctx, err)
	}
}

func (s *ledger) cacheError(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	metrics.Errors.Add(1)
	s.retryAfter.Store(time.Now().Add(time.Second).UnixNano())
	log.Printf("cache: %v", err)
}
