package domain

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

type Transaction struct {
	InputError  error `json:"-"`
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
	BudgetLimit   *float64 `json:"budget_limit,omitempty"`
	BudgetPercent *float64 `json:"budget_percent,omitempty"`
	Category      string   `json:"category"`
	Total         float64  `json:"total"`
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
	if t.InputError != nil {
		return t.InputError
	}
	if ToCents(t.Amount) <= 0 {
		return errors.New("transaction amount must be positive (at least 0.01)")
	}
	if t.Amount >= maxAmount {
		return errors.New("transaction amount is too large")
	}
	if strings.TrimSpace(t.Category) == "" {
		return errors.New("transaction category cannot be empty")
	}
	if float64(ToCents(t.Amount))/100 != t.Amount {
		return errors.New("amount must have at most two decimal places")
	}
	if err := CheckCategory(t.Category); err != nil {
		return err
	}
	if strings.ContainsRune(t.Description, 0) || utf8.RuneCountInString(t.Description) > 2048 {
		return errors.New("description must contain at most 2048 characters and no NUL")
	}
	if d, err := time.Parse(time.DateOnly, t.Date); err != nil || d.Year() < 1 {
		return fmt.Errorf("invalid transaction date %.32q, expected YYYY-MM-DD", t.Date)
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
	if float64(ToCents(b.Limit))/100 != b.Limit {
		return errors.New("limit must have at most two decimal places")
	}
	if strings.TrimSpace(b.Category) == "" {
		return errors.New("budget category cannot be empty")
	}
	return CheckCategory(b.Category)
}

func CheckCategory(s string) error {
	if strings.ContainsRune(s, 0) || utf8.RuneCountInString(s) > 100 {
		return errors.New("category must contain at most 100 characters and no NUL")
	}
	return nil
}
