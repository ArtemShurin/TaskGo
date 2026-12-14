package domain

import "testing"

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		label    string
		amount   float64
		category string
		valid    bool
	}{
		{"cent", 0.01, "еда", true}, {"empty", 1, " ", false}, {"zero", 0, "food", false}, {"negative", -1, "food", false}, {"fraction", 0.333, "food", false}, {"large", 1e12, "food", false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			for _, item := range []Validatable{Budget{Limit: tc.amount, Category: tc.category}, Transaction{Amount: tc.amount, Category: tc.category, Date: "2024-02-29"}} {
				if (item.Validate() == nil) != tc.valid {
					t.Errorf("%T validation", item)
				}
			}
		})
	}
	if (Transaction{Amount: 1, Category: "food", Date: "2026-02-29"}).Validate() == nil {
		t.Error("invalid date accepted")
	}
}
