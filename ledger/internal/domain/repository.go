package domain

import "context"

type BudgetRepository interface {
	UpsertBudget(context.Context, Budget) error
	// UpsertBudgets saves the whole batch atomically.
	UpsertBudgets(context.Context, []Budget) error
	Versions(context.Context) (Versions, error)
	ListBudgets(context.Context) ([]Budget, error)
}

type ExpenseRepository interface {
	HistoryPage(ctx context.Context, beforeDate string, beforeID int64, limit int) ([]Transaction, error)
	WithExpense(context.Context, func(ExpenseWriter) error) error
	ListTransactions(context.Context) ([]Transaction, error)
	ReportSnapshot(ctx context.Context, from, to string) ([]CategoryTotal, error)
}

type Versions struct{ Report, Budgets int64 }

// ExpenseWriter is valid only inside WithExpense, under the owner's write lock.
type ExpenseWriter interface {
	BudgetByCategory(context.Context, string) (Budget, bool, error)
	SumByCategory(context.Context, string, string) (float64, error)
	AddTransaction(context.Context, Transaction) (Transaction, error)
}
