package domain

import "testing"

func TestParseCents(t *testing.T) {
	for _, tt := range []struct {
		raw     string
		want    int64
		invalid bool
	}{
		{"1e-2", 1, false}, {"1111111111.09", 111111111109, false}, {"999999999999.99", 99999999999999, false},
		{"1.00000000000000000000001", 0, true}, {"0.001", 0, true}, {"1000000000000", 0, true}, {"1e99999", 0, true}, {"NaN", 0, true}, {"1/2", 0, true},
	} {
		t.Run(tt.raw, func(t *testing.T) {
			got, err := ParseCents(tt.raw)
			if (err != nil) != tt.invalid || got != tt.want {
				t.Fatalf("got %d %v", got, err)
			}
		})
	}
}
