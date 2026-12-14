package api

import (
	"net/http"
	"time"

	auth "gateway/auth/v1"
	pb "gateway/ledger/v1"
)

type handlers struct{ svc pb.LedgerServiceClient }

func NewRouter(svc pb.LedgerServiceClient, accounts auth.AuthServiceClient, key []byte, timeout time.Duration) http.Handler {
	h := handlers{svc: svc}
	mux := http.NewServeMux()

	root := http.NewServeMux()
	root.HandleFunc("GET /ping", h.pingHandler)
	root.HandleFunc("POST /api/auth/register", credentials(accounts, true))
	root.HandleFunc("POST /api/auth/login", credentials(accounts, false))
	root.Handle("/api/", authorize(key, mux))
	root.HandleFunc("/", notFoundHandler)
	mux.HandleFunc("POST /api/transactions/import.csv", h.importCSV)
	mux.HandleFunc("GET /api/transactions/export.csv", h.exportCSV)
	mux.HandleFunc("/api/transactions/import.csv", methodNotAllowedHandler)
	mux.HandleFunc("/api/transactions/export.csv", methodNotAllowedHandler)

	mux.HandleFunc("POST /api/transactions", h.createTransactionHandler)
	mux.HandleFunc("GET /api/transactions", h.listTransactionsHandler)
	mux.HandleFunc("/api/transactions", methodNotAllowedHandler)

	mux.HandleFunc("POST /api/transactions/bulk", h.importTransactions)
	mux.HandleFunc("/api/transactions/bulk", methodNotAllowedHandler)

	mux.HandleFunc("POST /api/budgets", h.createBudgetHandler)
	mux.HandleFunc("GET /api/budgets", h.listBudgetsHandler)
	mux.HandleFunc("/api/budgets", methodNotAllowedHandler)

	mux.HandleFunc("GET /api/reports/summary", h.reportSummaryHandler)
	mux.HandleFunc("/api/reports/summary", methodNotAllowedHandler)

	mux.HandleFunc("/", notFoundHandler)

	return LoggingMiddleware(JSONContentTypeMiddleware(TimeoutMiddleware(timeout, root)))
}
