package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	pb "gateway/ledger/v1"
)

const defaultWorkers = 4
const maxWorkers = 64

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
		if len(values) != 1 || err != nil || n < 1 || n > maxWorkers {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("workers must be an integer from 1 to %d", maxWorkers))
			return
		}
		workers = n
	}

	var batch []CreateTransactionRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	if err := decoder.Decode(&batch); err != nil || batch == nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "expected a JSON array of transactions")
		return
	}

	txs := make([]*pb.CreateTransactionRequest, len(batch))
	for i, item := range batch {
		if r.Context().Err() != nil {
			writeTimeout(w)
			return
		}
		txs[i] = item.ToProto()
	}
	summary, err := h.svc.ImportTransactions(r.Context(), &pb.ImportTransactionsRequest{Transactions: txs, Workers: int32(workers)})
	if err != nil {
		writeRPCError(w, r, err)
		return
	}
	writeImport(w, summary)
}

func writeImport(w http.ResponseWriter, summary *pb.ImportTransactionsResponse) {
	resp := importResponse{Accepted: summary.Accepted, Rejected: summary.Rejected, Errors: make([]importErrorResponse, len(summary.Errors))}
	for i, item := range summary.Errors {
		resp.Errors[i] = importErrorResponse{Index: int(item.Index), Error: item.Error}
	}
	writeJSON(w, http.StatusOK, resp)
}
