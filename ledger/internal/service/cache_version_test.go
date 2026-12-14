package service

import (
	"context"
	"testing"
	"time"
)

type probeCache struct {
	Cache
	filled, deleted bool
}

func (p *probeCache) SetJSON(context.Context, string, any, time.Duration) error {
	p.filled = true
	return nil
}
func (p *probeCache) DeleteByPattern(ctx context.Context, _ string) error {
	p.deleted = ctx.Err() == nil
	return ctx.Err()
}

func TestOldCalculationCannotRefillCache(t *testing.T) {
	c := new(probeCache)
	s := &ledger{cache: c}
	rev := s.version(t.Context()).snapshot()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.invalidate(ctx, false)
	if err := s.fill(t.Context(), rev, "report", nil, time.Second); err != nil || c.filled || !c.deleted {
		t.Fatal("stale report after write")
	}
}
