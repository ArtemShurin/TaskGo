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
	AddTransaction(context.Context, Transaction) (Transaction, error)
	ListTransactions(context.Context) ([]Transaction, error)
	SumByCategory(context.Context, string) (float64, error)
	CategoryTotals(ctx context.Context, from, to string) ([]CategoryTotal, error)
}
