package api

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"

	"ledger/app"
	"ledger/dbtest"
)

const bulkURL = "/api/transactions/bulk"

func TestBulkImport(t *testing.T) {
	svc := dbtest.NewService(t, nil)
	if err := svc.SetBudget(t.Context(), app.Budget{Category: "food", Limit: 50}); err != nil {
		t.Fatal(err)
	}
	rec := doRequest(t, svc, http.MethodPost, bulkURL+"?workers=4", `[
 {"amount":10,"category":"food","description":"lunch","date":"2025-03-01"},
 {"amount":-1,"category":"food","date":"2025-03-01"},
 {"amount":51,"category":"food","date":"2025-03-01"},
 {"amount":20,"category":"bus","date":"2025-03-02"}
 ]`)
	assertStatus(t, rec, 200)
	var got importResponse
	decodeBody(t, rec, &got)
	if got.Accepted != 2 || got.Rejected != 2 || len(got.Errors) != 2 || got.Errors[0].Index != 1 || got.Errors[0].Error != "transaction amount must be positive (at least 0.01)" || got.Errors[1] != (importErrorResponse{2, "budget exceeded"}) {
		t.Fatal(rec.Body.String())
	}
	list, err := svc.ListTransactions(t.Context())
	if err != nil || len(list) != 2 || list[1].Description != "lunch" {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	empty := doRequest(t, svc, http.MethodPost, bulkURL, "[]")
	assertStatus(t, empty, 200)
	body := empty.Body.String()
	if body != "{\"accepted\":0,\"rejected\":0,\"errors\":[]}\n" {
		t.Fatal(body)
	}
}

func TestBulkInvalidRequests(t *testing.T) {
	for _, body := range []string{"", "{}", "null", "[", "[] []"} {
		assertStatus(t, doRequest(t, nil, http.MethodPost, bulkURL, body), 400)
	}
	for _, value := range []string{"", "0", "-1", "1.5", "65", "4&workers=5"} {
		assertStatus(t, doRequest(t, nil, http.MethodPost, bulkURL+"?workers="+value, "[]"), 400)
	}
	assertStatus(t, doRequest(t, nil, http.MethodGet, bulkURL, ""), 405)
}

type canceledImporter struct{ app.Service }

func (canceledImporter) ImportTransactions(ctx context.Context, txs []app.Transaction, workers int) (app.ImportSummary, error) {
	if workers != 4 {
		panic("unexpected default worker count")
	}
	<-ctx.Done()
	return app.ImportSummary{Accepted: 1}, ctx.Err()
}

func TestBulkTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rec := doRequest(t, canceledImporter{}, http.MethodPost, bulkURL, "[{},{}]")
		assertStatus(t, rec, 504)
		assertErrorBody(t, rec, "request timed out or canceled")
	})
}
