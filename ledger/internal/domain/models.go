package domain

import (
	"errors"
	"fmt"
	"math"
	"time"
)

type Transaction struct {
	ID          int
	Amount      float64
	Category    string
	Description string
	Date        string
}

type Budget struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
	Period   string  `json:"period"`
}

type CategoryTotal struct {
	Category string  `json:"category"`
	Total    float64 `json:"total"`
}

type ReportSummary struct {
	From       string          `json:"from"`
	To         string          `json:"to"`
	Total      float64         `json:"total"`
	ByCategory []CategoryTotal `json:"by_category"`
}

func ToCents(v float64) int64 {
	return int64(math.Round(v * 100))
}

const maxAmount = 1e12

type Validatable interface {
	Validate() error
}

func (t Transaction) Validate() error {
	if ToCents(t.Amount) <= 0 {
		return errors.New("transaction amount must be positive (at least 0.01)")
	}
	if t.Amount >= maxAmount {
		return errors.New("transaction amount is too large")
	}
	if t.Category == "" {
		return errors.New("transaction category cannot be empty")
	}
	if _, err := time.Parse(time.DateOnly, t.Date); err != nil {
		return fmt.Errorf("invalid transaction date %q, expected YYYY-MM-DD", t.Date)
	}
	return nil
}

func (b Budget) Validate() error {
	if ToCents(b.Limit) <= 0 {
		return errors.New("budget limit must be positive (at least 0.01)")
	}
	if b.Limit >= maxAmount {
		return errors.New("budget limit is too large")
	}
	if b.Category == "" {
		return errors.New("budget category cannot be empty")
	}
	return nil
}
