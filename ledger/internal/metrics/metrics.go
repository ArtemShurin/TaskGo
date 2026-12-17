package metrics

import (
	"fmt"
	"net/http"
	"sync/atomic"
)

type Counters struct{ Hits, Misses atomic.Uint64 }

var Reports, Budgets Counters
var Errors atomic.Uint64

// Fixed labels keep the number of time series independent of user IDs and dates.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprintln(w, "# TYPE ledger_cache_requests_total counter")
		for _, entry := range []struct {
			name string
			c    *Counters
		}{{"reports", &Reports}, {"budgets", &Budgets}} {
			fmt.Fprintf(w, "ledger_cache_requests_total{cache=%q,result=\"hit\"} %d\n", entry.name, entry.c.Hits.Load())
			fmt.Fprintf(w, "ledger_cache_requests_total{cache=%q,result=\"miss\"} %d\n", entry.name, entry.c.Misses.Load())
		}
		fmt.Fprintf(w, "# TYPE ledger_cache_errors_total counter\nledger_cache_errors_total %d\n", Errors.Load())
	})
	return mux
}
