package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"

	"ledger/app"
)

const defaultWorkers = 4

type importErrorResponse struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}
type importResponse struct {
	Accepted int64                 `json:"accepted"`
	Rejected int64                 `json:"rejected"`
	Errors   []importErrorResponse `json:"errors"`
}

func (h handlers) importTransactions(w http.ResponseWriter, r *http.Request) {
	workers := defaultWorkers
	if values, ok := r.URL.Query()["workers"]; ok {
		n, err := strconv.Atoi(values[0])
		if len(values) != 1 || err != nil || n < 1 || n > app.MaxWorkers {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("workers must be an integer from 1 to %d", app.MaxWorkers))
			return
		}
		workers = n
	}

	var batch []CreateTransactionRequest
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&batch); err != nil || batch == nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "expected a JSON array of transactions")
		return
	}

	txs := make([]app.Transaction, len(batch))
	for i, item := range batch {
		if r.Context().Err() != nil {
			writeTimeout(w)
			return
		}
		txs[i] = item.ToDomain()
	}
	summary, err := h.svc.ImportTransactions(r.Context(), txs, workers)
	if canceled(w, r, err) {
		return
	}
	if err != nil {
		log.Printf("import transactions: %v", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	resp := importResponse{Accepted: summary.Accepted, Rejected: summary.Rejected, Errors: make([]importErrorResponse, len(summary.Errors))}
	for i, item := range summary.Errors {
		var validation *app.ValidationError
		message := "internal server error"
		if errors.As(item.Err, &validation) || errors.Is(item.Err, app.ErrBudgetExceeded) {
			message = item.Err.Error()
		} else {
			log.Printf("import transaction at index %d: %v", item.Index, item.Err)
		}
		resp.Errors[i] = importErrorResponse{Index: item.Index, Error: message}
	}
	writeJSON(w, http.StatusOK, resp)
}
