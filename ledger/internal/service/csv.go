package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"ledger/internal/domain"
)

func csvError(msg string) error { return &ValidationError{Err: errors.New(msg)} }

func (s *ledger) ImportCSV(ctx context.Context, data []byte) (ImportSummary, error) {
	result := ImportSummary{Errors: []ImportError{}}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return result, csvError("expected UTF-8 CSV")
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	r := csv.NewReader(bytes.NewReader(data))
	if bytes.HasPrefix(data, []byte("amount;")) {
		r.Comma = ';'
	}
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil || len(header) != 4 || strings.Join(header, ",") != "amount,category,description,date" {
		return result, csvError("expected CSV header amount,category,description,date")
	}
	// Parse before writing so a broken quote cannot leave a half-read file.
	rows, err := r.ReadAll()
	if err != nil {
		return result, csvError("invalid CSV syntax")
	}
	for i, row := range rows {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		var failure error
		if len(row) != 4 {
			failure = csvError("expected four fields")
		} else {
			cents, err := domain.ParseCents(strings.Replace(strings.TrimSpace(row[0]), ",", ".", 1))
			if err != nil {
				failure = csvError("invalid amount")
			} else {
				_, failure = s.AddTransaction(ctx, domain.Transaction{Amount: float64(cents) / 100, Category: strings.TrimSpace(row[1]), Description: row[2], Date: strings.TrimSpace(row[3])})
			}
		}
		if failure != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			result.Rejected++
			result.Errors = append(result.Errors, ImportError{Index: i, Err: failure})
		} else {
			result.Accepted++
		}
	}
	return result, nil
}

// Prevent spreadsheet software from treating untrusted labels as formulas.
func csvText(v string) string {
	trimmed := strings.TrimSpace(v)
	if trimmed != "" && strings.ContainsAny(trimmed[:1], "=+-@") {
		return "'" + v
	}
	return v
}

func (s *ledger) ExportCSV(ctx context.Context) ([]byte, error) {
	list, err := s.ListTransactions(ctx)
	if err != nil {
		return nil, err
	}
	return EncodeCSV(ctx, list, true)
}

// A bounded page also fits the gRPC limit after CSV escaping.
const PageSize = 128

func (s *ledger) HistoryPage(ctx context.Context, date string, id int64) ([]domain.Transaction, error) {
	return s.expenses.HistoryPage(ctx, date, id, PageSize)
}

func EncodeCSV(ctx context.Context, list []domain.Transaction, header bool) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if header {
		writer.Write([]string{"amount", "category", "description", "date"})
	}
	for _, tx := range list {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		writer.Write([]string{strconv.FormatFloat(tx.Amount, 'f', 2, 64), csvText(tx.Category), csvText(tx.Description), tx.Date})
	}
	writer.Flush()
	return buf.Bytes(), writer.Error()
}
