package main

import (
	"ledger/dbtest"
	"ledger/internal/domain"
	"strings"
	"testing"
)

func TestPrivateCSV(t *testing.T) {
	s := dbtest.NewService(t, nil)
	ctx := domain.WithOwner(t.Context(), 12)
	if err := s.SetBudget(ctx, domain.Budget{Category: "food", Limit: 100}); err != nil {
		t.Fatal(err)
	}
	const header = "amount,category,description,date\n"
	for _, bad := range []string{"", header + "1,food,\"a", header + "\x00"} {
		if _, err := s.ImportCSV(ctx, []byte(bad)); err == nil {
			t.Fatal("invalid file accepted")
		}
	}
	result, err := s.ImportCSV(ctx, []byte(header+"60,food,=x,2026-03-31\n60,food,,2026-03-31\n60,food,,2026-04-01\nNaN,food,,2026-04-01"))
	if err != nil || result.Accepted != 2 || result.Rejected != 2 || result.Errors[0].Index != 1 || result.Errors[1].Index != 3 {
		t.Fatal(result, err)
	}
	data, err := s.ExportCSV(ctx)
	if err != nil || !strings.Contains(string(data), "'=x") {
		t.Fatal(string(data), err)
	}
	other, err := s.ExportCSV(domain.WithOwner(t.Context(), 13))
	if err != nil || string(other) != header {
		t.Fatal(string(other), err)
	}
	r, err := s.GetReportSummary(ctx, "2026-03-31", "2026-04-01")
	if err != nil || r.Total != 120 || len(r.ByCategory) != 1 || *r.ByCategory[0].BudgetPercent != 60 {
		t.Fatal(r, err)
	}
}
