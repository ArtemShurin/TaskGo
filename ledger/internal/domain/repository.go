package domain

import "context"

type BudgetRepository interface {
	UpsertBudget(context.Context, Budget) error
	// UpsertBudgets saves the whole batch atomically.
	UpsertBudgets(context.Context, []Budget) error
	BudgetByCategory(context.Context, string) (Budget, bool, error)
	ListBudgets(context.Context) ([]Budget, error)
}

type ExpenseRepository interface {
	HistoryPage(ctx context.Context, beforeDate string, beforeID int64, limit int) ([]Transaction, error)
	AddTransaction(context.Context, Transaction) (Transaction, error)
	ListTransactions(context.Context) ([]Transaction, error)
	SumByCategory(context.Context, string, string) (float64, error)
	Categories(ctx context.Context, from, to string) ([]string, error)
	SumForPeriod(ctx context.Context, category, from, to string) (float64, error)
}
