package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetrics(t *testing.T) {
	Reports.Hits.Store(3)
	Budgets.Misses.Store(5)
	Errors.Store(1)
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	for _, line := range []string{
		`ledger_cache_requests_total{cache="reports",result="hit"} 3`,
		`ledger_cache_requests_total{cache="budgets",result="miss"} 5`,
		"ledger_cache_errors_total 1",
	} {
		if !strings.Contains(w.Body.String(), line+"\n") {
			t.Fatal(w.Body.String())
		}
	}
}
