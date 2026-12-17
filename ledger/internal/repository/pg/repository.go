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

func (r expenseWriter) BudgetByCategory(ctx context.Context, category string) (domain.Budget, bool, error) {
	b := domain.Budget{Category: category}
	err := r.db.QueryRowContext(ctx, `SELECT limit_amount FROM budgets WHERE category = $1 AND user_id=$2`, category, domain.Owner(ctx)).Scan(&b.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, false, nil
	}
	if err != nil {
		return domain.Budget{}, false, fmt.Errorf("get budget: %w", err)
	}
	return b, true, nil
}

func (r expenseWriter) SumByCategory(ctx context.Context, category, date string) (float64, error) {
	var spent float64
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE category = $1 AND user_id=$2 AND date >= date_trunc('month',$3::date)::date AND date < (date_trunc('month',$3::date)+interval '1 month')::date`, category, domain.Owner(ctx), date).Scan(&spent)
	if err != nil {
		return 0, fmt.Errorf("get spent amount: %w", err)
	}
	return spent, nil
}

func (r expenseWriter) AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	if err := r.db.QueryRowContext(ctx,
		`INSERT INTO expenses (amount, category, description, date,user_id)
		 VALUES ($1, $2, $3, $4,$5) RETURNING id`,
		tx.Amount, tx.Category, tx.Description, tx.Date, domain.Owner(ctx),
	).Scan(&tx.ID); err != nil {
		return domain.Transaction{}, fmt.Errorf("insert expense: %w", err)
	}
	return tx, nil
}

func (r *Repository) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return r.HistoryPage(ctx, "", 0, 0)
}

func (r *Repository) HistoryPage(ctx context.Context, beforeDate string, beforeID int64, limit int) ([]domain.Transaction, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, amount, category, description, date
 FROM expenses WHERE user_id=$1 AND (date,id)<(COALESCE(NULLIF($2,'')::date,'infinity'::date),$3)
 ORDER BY date DESC,id DESC LIMIT NULLIF($4,0)`, domain.Owner(ctx), beforeDate, beforeID, limit)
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
		`SELECT category, limit_amount FROM budgets WHERE user_id=$1 ORDER BY category`, domain.Owner(ctx))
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
	return r.UpsertBudgets(ctx, []domain.Budget{b})
}

type expenseWriter struct{ db *sql.Tx }

func (r *Repository) Versions(ctx context.Context) (domain.Versions, error) {
	var v domain.Versions
	err := r.db.QueryRowContext(ctx, "SELECT report_version,budget_version FROM ledger_versions WHERE user_id=$1", domain.Owner(ctx)).Scan(&v.Report, &v.Budgets)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil
	}
	return v, err
}

// The upsert locks even the first write for an owner with no existing budget.
// READ COMMITTED gives the next statement a fresh snapshot after a lock wait.
func (r *Repository) write(ctx context.Context, budget bool, fn func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO ledger_versions (user_id,report_version,budget_version)
 VALUES ($1,1,CASE WHEN $2 THEN 1 ELSE 0 END)
 ON CONFLICT (user_id) DO UPDATE SET report_version=ledger_versions.report_version+1,
 budget_version=ledger_versions.budget_version+EXCLUDED.budget_version`, domain.Owner(ctx), budget)
	if err != nil {
		return fmt.Errorf("lock ledger: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) WithExpense(ctx context.Context, fn func(domain.ExpenseWriter) error) error {
	return r.write(ctx, false, func(tx *sql.Tx) error { return fn(expenseWriter{tx}) })
}

func (r *Repository) UpsertBudgets(ctx context.Context, list []domain.Budget) error {
	if len(list) == 0 {
		return nil
	}
	return r.write(ctx, true, func(tx *sql.Tx) error {
		for _, b := range list {
			if err := upsertBudget(ctx, tx, b); err != nil {
				return fmt.Errorf("upsert budget %q: %w", b.Category, err)
			}
		}
		return nil
	})
}

func upsertBudget(ctx context.Context, e *sql.Tx, b domain.Budget) error {
	_, err := e.ExecContext(ctx,
		`INSERT INTO budgets (category, limit_amount,user_id) VALUES ($1, $2,$3)
		 ON CONFLICT (user_id, category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount`,
		b.Category, b.Limit, domain.Owner(ctx))
	return err
}

// One statement gives all amounts and limits the same MVCC snapshot.
func (r *Repository) ReportSnapshot(ctx context.Context, from, to string) ([]domain.CategoryTotal, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT e.category, SUM(e.amount), b.limit_amount
 FROM expenses e LEFT JOIN budgets b ON b.user_id=e.user_id AND b.category=e.category
 WHERE e.user_id=$1 AND e.date BETWEEN $2 AND $3
 GROUP BY e.category,b.limit_amount ORDER BY e.category`, domain.Owner(ctx), from, to)
	if err != nil {
		return nil, fmt.Errorf("report snapshot: %w", err)
	}
	defer rows.Close()
	result := []domain.CategoryTotal{}
	for rows.Next() {
		var item domain.CategoryTotal
		if err := rows.Scan(&item.Category, &item.Total, &item.BudgetLimit); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
