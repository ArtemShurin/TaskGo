package service

import "context"

// Single and bulk writes share the same check-and-insert lock per category.
type categoryLock struct {
	token chan struct{}
	refs  int
}

func (s *ledger) lockCategory(ctx context.Context, category string) (func(), error) {
	s.categoryMu.Lock()
	lock := s.categories[category]
	if lock == nil {
		lock = &categoryLock{token: make(chan struct{}, 1)}
		s.categories[category] = lock
	}
	lock.refs++
	s.categoryMu.Unlock()

	unref := func() {
		s.categoryMu.Lock()
		defer s.categoryMu.Unlock()
		lock.refs--
		if lock.refs == 0 {
			delete(s.categories, category)
		}
	}
	select {
	case <-ctx.Done():
		unref()
		return nil, ctx.Err()
	case lock.token <- struct{}{}:
		return func() { <-lock.token; unref() }, nil
	}
}
