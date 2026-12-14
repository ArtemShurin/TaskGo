package api

import (
	"strings"
	"testing"
)

func TestLedgerInputBoundaries(t *testing.T) {
	client := testClient(t, false)
	const tx = "/api/transactions"
	const b = "/api/budgets"
	for _, tc := range []struct {
		path, body string
		code       int
	}{
		{b, `{"category":" food ","limit":1}`, 201},
		{tx, `{"amount":1,"date":"2026-03-01","category":"food"}`, 201},
		{tx, `{"amount":0.01,"date":"2026-03-02","category":"food "}`, 409},
		{tx, `{"amount":1111111111.09,"date":"2026-03-01","category":"other"}`, 201},
		{tx, `{"amount":1.000000000000000000001,"date":"2026-03-01","category":"other"}`, 400},
		{tx, `{"amount":1,"date":"0000-03-01","category":"other"}`, 400},
		{tx, `{"amount":1,"date":"2026-03-01","category":"other","description":"\u0000"}`, 400},
		{tx, `{"amount":1,"date":"2026-03-01","category":"other","description":"` + strings.Repeat("x", 2049) + `"}`, 400},
		{b, `{"category":"other","limit":1.000000001}`, 400},
		{b, `{"category":"` + strings.Repeat("x", 101) + `","limit":1}`, 400},
	} {
		assertStatus(t, doRequest(t, client, "POST", tc.path, tc.body), tc.code)
	}
	assertStatus(t, doRequest(t, client, "GET", "/api/reports/summary?from=0000-01-01&to=2026-03-01", ""), 400)
}
