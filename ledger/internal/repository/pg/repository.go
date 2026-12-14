package pg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"ledger/internal/domain"
)

type Repository struct{ db *sql.DB }

var _ domain.BudgetRepository = (*Repository)(nil)
var _ domain.ExpenseRepository = (*Repository)(nil)

func New(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) BudgetByCategory(ctx context.Context, category string) (domain.Budget, bool, error) {
	b := domain.Budget{Category: category}
	err := r.db.QueryRowContext(ctx, `SELECT limit_amount FROM budgets WHERE category = $1`, category).Scan(&b.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, false, nil
	}
	if err != nil {
		return domain.Budget{}, false, fmt.Errorf("get budget: %w", err)
	}
	return b, true, nil
}

func (r *Repository) SumByCategory(ctx context.Context, category string) (float64, error) {
	var spent float64
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE category = $1`, category).Scan(&spent)
	if err != nil {
		return 0, fmt.Errorf("get spent amount: %w", err)
	}
	return spent, nil
}

func (r *Repository) AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	if err := r.db.QueryRowContext(ctx,
		`INSERT INTO expenses (amount, category, description, date)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		tx.Amount, tx.Category, tx.Description, tx.Date,
	).Scan(&tx.ID); err != nil {
		return domain.Transaction{}, fmt.Errorf("insert expense: %w", err)
	}
	return tx, nil
}

func (r *Repository) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, amount, category, description, date
		 FROM expenses ORDER BY date DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list expenses: %w", err)
	}
	defer rows.Close()

	result := []domain.Transaction{}
	for rows.Next() {
		var (
			tx          domain.Transaction
			description sql.NullString
			date        time.Time
		)
		if err := rows.Scan(&tx.ID, &tx.Amount, &tx.Category, &description, &date); err != nil {
			return nil, fmt.Errorf("scan expense: %w", err)
		}
		tx.Description = description.String
		tx.Date = date.Format(time.DateOnly)
		result = append(result, tx)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list expenses: %w", err)
	}
	return result, nil
}

func (r *Repository) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT category, limit_amount FROM budgets ORDER BY category`)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	defer rows.Close()

	result := []domain.Budget{}
	for rows.Next() {
		var b domain.Budget
		if err := rows.Scan(&b.Category, &b.Limit); err != nil {
			return nil, fmt.Errorf("scan budget: %w", err)
		}
		result = append(result, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	return result, nil
}

func (r *Repository) UpsertBudget(ctx context.Context, b domain.Budget) error {
	return upsertBudget(ctx, r.db, b)
}

func (r *Repository) UpsertBudgets(ctx context.Context, list []domain.Budget) error {
	sqlTx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer sqlTx.Rollback()

	for _, b := range list {
		if err := upsertBudget(ctx, sqlTx, b); err != nil {
			return fmt.Errorf("upsert budget %q: %w", b.Category, err)
		}
	}
	if err := sqlTx.Commit(); err != nil {
		return fmt.Errorf("commit budgets: %w", err)
	}

	return nil
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func upsertBudget(ctx context.Context, e execer, b domain.Budget) error {
	_, err := e.ExecContext(ctx,
		`INSERT INTO budgets (category, limit_amount) VALUES ($1, $2)
		 ON CONFLICT (category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount`,
		b.Category, b.Limit)
	return err
}

func (r *Repository) Categories(ctx context.Context, from, to string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT DISTINCT category FROM expenses
 WHERE date BETWEEN $1 AND $2 ORDER BY category`, from, to)
	if err != nil {
		return nil, fmt.Errorf("report categories: %w", err)
	}
	defer rows.Close()
	var categories []string
	for rows.Next() {
		var category string
		if err := rows.Scan(&category); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		categories = append(categories, category)
	}
	return categories, rows.Err()
}

func (r *Repository) SumForPeriod(ctx context.Context, category, from, to string) (float64, error) {
	var total float64
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM expenses
 WHERE category=$1 AND date BETWEEN $2 AND $3`, category, from, to).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("report category sum: %w", err)
	}
	return total, nil
}
