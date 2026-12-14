package api

import (
	"net/http"
	"time"

	pb "gateway/ledger/v1"
)

type handlers struct{ svc pb.LedgerServiceClient }

func NewRouter(svc pb.LedgerServiceClient) http.Handler {
	return NewRouterWithTimeout(svc, DefaultTimeout)
}

func NewRouterWithTimeout(svc pb.LedgerServiceClient, timeout time.Duration) http.Handler {
	h := handlers{svc: svc}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /ping", h.pingHandler)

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

	return LoggingMiddleware(JSONContentTypeMiddleware(TimeoutMiddleware(timeout, mux)))
}
