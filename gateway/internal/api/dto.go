package api

import (
	"encoding/json"
	"errors"

	pb "gateway/ledger/v1"
)

// Preserve numeric JSON tokens exactly, including bulk items.
type decimal string

func (d *decimal) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || b[0] == '"' {
		return errors.New("expected a number")
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*d = decimal(n)
	return nil
}

type CreateTransactionRequest struct {
	Amount      decimal `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type TransactionResponse struct {
	ID          int     `json:"id"`
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    decimal `json:"limit"`
}

type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
	Period   string  `json:"period"`
}

type CategoryTotalResponse struct {
	BudgetLimit   *float64 `json:"budget_limit,omitempty"`
	BudgetPercent *float64 `json:"budget_percent,omitempty"`
	Category      string   `json:"category"`
	Total         float64  `json:"total"`
}

type ReportSummaryResponse struct {
	From       string                  `json:"from"`
	To         string                  `json:"to"`
	Total      float64                 `json:"total"`
	ByCategory []CategoryTotalResponse `json:"by_category"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func (r CreateTransactionRequest) ToProto() *pb.CreateTransactionRequest {
	return &pb.CreateTransactionRequest{
		AmountDecimal: string(r.Amount),
		Category:      r.Category,
		Description:   r.Description,
		Date:          r.Date,
	}
}

func NewTransactionResponse(tx *pb.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          int(tx.Id),
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date,
	}
}

func (r CreateBudgetRequest) ToProto() *pb.CreateBudgetRequest {
	return &pb.CreateBudgetRequest{
		Category:     r.Category,
		LimitDecimal: string(r.Limit),
	}
}

func NewReportSummaryResponse(r *pb.ReportSummaryResponse) ReportSummaryResponse {
	resp := ReportSummaryResponse{
		From:       r.From,
		To:         r.To,
		Total:      r.Total,
		ByCategory: make([]CategoryTotalResponse, 0, len(r.ByCategory)),
	}
	for _, ct := range r.ByCategory {
		resp.ByCategory = append(resp.ByCategory, CategoryTotalResponse{Category: ct.Category, Total: ct.Total, BudgetLimit: ct.BudgetLimit, BudgetPercent: ct.BudgetPercent})
	}
	return resp
}

func NewBudgetResponse(b *pb.Budget) BudgetResponse {
	return BudgetResponse{
		Category: b.Category,
		Limit:    b.Limit,
		Period:   b.Period,
	}
}
