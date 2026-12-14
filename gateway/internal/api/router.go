package api

import (
	"net/http"

	"ledger/app"
)

type handlers struct{ svc app.Service }

func NewRouter(svc app.Service) http.Handler {
	h := handlers{svc: svc}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /ping", pingHandler)

	mux.HandleFunc("POST /api/transactions", h.createTransactionHandler)
	mux.HandleFunc("GET /api/transactions", h.listTransactionsHandler)
	mux.HandleFunc("/api/transactions", methodNotAllowedHandler)

	mux.HandleFunc("POST /api/budgets", h.createBudgetHandler)
	mux.HandleFunc("GET /api/budgets", h.listBudgetsHandler)
	mux.HandleFunc("/api/budgets", methodNotAllowedHandler)

	mux.HandleFunc("GET /api/reports/summary", h.reportSummaryHandler)
	mux.HandleFunc("/api/reports/summary", methodNotAllowedHandler)

	mux.HandleFunc("/", notFoundHandler)

	return LoggingMiddleware(JSONContentTypeMiddleware(mux))
}
