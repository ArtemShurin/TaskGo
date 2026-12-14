package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	pb "gateway/ledger/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (h handlers) pingHandler(w http.ResponseWriter, r *http.Request) {
	if _, err := h.svc.Ping(r.Context(), &emptypb.Empty{}); err != nil {
		writeRPCError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, "pong")
}

func (h handlers) createTransactionHandler(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	tx := req.ToProto()

	created, err := h.svc.AddTransaction(r.Context(), tx)
	if err != nil {
		writeRPCError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, NewTransactionResponse(created))
}

func (h handlers) listTransactionsHandler(w http.ResponseWriter, r *http.Request) {
	resp := []TransactionResponse{}
	err := h.history(r, false, func(page *pb.HistoryResponse) {
		for _, tx := range page.Transactions {
			resp = append(resp, NewTransactionResponse(tx))
		}
	})
	if err != nil {
		writeRPCError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h handlers) createBudgetHandler(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	b := req.ToProto()

	created, err := h.svc.SetBudget(r.Context(), b)
	if err != nil {
		writeRPCError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, NewBudgetResponse(created))
}

func (h handlers) listBudgetsHandler(w http.ResponseWriter, r *http.Request) {
	budgets, err := h.svc.ListBudgets(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeRPCError(w, r, err)
		return
	}

	resp := make([]BudgetResponse, 0, len(budgets.Budgets))
	for _, b := range budgets.Budgets {
		resp = append(resp, NewBudgetResponse(b))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h handlers) reportSummaryHandler(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		writeError(w, http.StatusBadRequest, "query parameters from and to are required (YYYY-MM-DD)")
		return
	}

	report, err := h.svc.GetReportSummary(r.Context(), &pb.ReportSummaryRequest{From: from, To: to})
	if err != nil {
		writeRPCError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, NewReportSummaryResponse(report))
}

func notFoundHandler(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "not found")
}

func methodNotAllowedHandler(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("failed to write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, ErrorResponse{Error: msg})
}

func writeRPCError(w http.ResponseWriter, r *http.Request, err error) {
	st := status.Convert(err)
	if r.Context().Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		writeTimeout(w)
		return
	}
	switch st.Code() {
	case codes.Unauthenticated:
		writeError(w, 401, st.Message())
	case codes.InvalidArgument:
		writeError(w, http.StatusBadRequest, st.Message())
	case codes.FailedPrecondition, codes.Aborted, codes.AlreadyExists:
		writeError(w, http.StatusConflict, st.Message())
	case codes.DeadlineExceeded, codes.Canceled:
		writeTimeout(w)
	default:
		log.Printf("RPC %s: %v", r.URL.Path, err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}
