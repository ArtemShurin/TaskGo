package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"ledger/app"
	"ledger/internal/domain"
)

func CheckValid(v domain.Validatable) error {
	return v.Validate()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	log.Println("Ledger service started")

	ctx := context.Background()
	svc, closeFn, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer closeFn()
	fmt.Println("\nloading budgets.json")
	if err := loadBudgetsFile(ctx, svc, "budgets.json"); err != nil {
		log.Printf("failed to load budgets: %v", err)
	} else {
		fmt.Println("budgets loaded")
	}

	fmt.Println("\nvalidation via Validatable interface:")
	items := []domain.Validatable{
		domain.Transaction{Amount: 100, Category: "еда", Date: "2026-10-09"},
		domain.Transaction{Amount: -50, Category: "еда", Date: "2026-10-09"},
		domain.Transaction{Amount: 100, Category: "", Date: "2026-10-09"},
		domain.Transaction{Amount: 100, Category: "еда", Date: "09.10.2026"},
		domain.Budget{Category: "книги", Limit: 1000, Period: "month"},
		domain.Budget{Category: "книги", Limit: 0, Period: "month"},
		domain.Budget{Category: "", Limit: 1000, Period: "month"},
	}
	for _, v := range items {
		if err := CheckValid(v); err != nil {
			log.Printf("invalid %T: %v", v, err)
		} else {
			fmt.Printf("valid %T: %+v\n", v, v)
		}
	}

	budgets, err := svc.ListBudgets(ctx)
	if err != nil {
		return fmt.Errorf("failed to list budgets: %v", err)
	}
	fmt.Println("\nbudgets:")
	for _, b := range budgets {
		fmt.Printf("%s: %.2f per %s\n", b.Category, b.Limit, b.Period)
	}

	transactions, err := svc.ListTransactions(ctx)
	if err != nil {
		return fmt.Errorf("failed to list transactions: %v", err)
	}
	fmt.Println("\ntransactions:")
	for _, tx := range transactions {
		fmt.Printf("%d) %s %.2f - %s (%s)\n", tx.ID, tx.Category, tx.Amount, tx.Description, tx.Date)
	}

	from, to := "2025-01-01", time.Now().Format(time.DateOnly)
	fmt.Printf("\nreport summary %s .. %s (called twice: miss, then hit):\n", from, to)
	var report domain.ReportSummary
	for range 2 {
		start := time.Now()
		report, err = svc.GetReportSummary(ctx, from, to)
		if err != nil {
			return fmt.Errorf("failed to build report: %v", err)
		}
		fmt.Printf("total %.2f, categories %d, took %s\n", report.Total, len(report.ByCategory), time.Since(start))
	}
	for _, ct := range report.ByCategory {
		fmt.Printf("  %s: %.2f\n", ct.Category, ct.Total)
	}
	return nil
}

func loadBudgetsFile(ctx context.Context, svc app.Service, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return svc.LoadBudgets(ctx, bufio.NewReader(file))
}
