package rpc

import (
	"context"
	"errors"
	"log"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"ledger/internal/domain"
	"ledger/internal/service"
	pb "ledger/ledger/v1"
)

type server struct {
	pb.UnimplementedLedgerServiceServer
	svc service.Service
}

func NewServer(svc service.Service) *grpc.Server {
	s := grpc.NewServer()
	pb.RegisterLedgerServiceServer(s, &server{svc: svc})
	return s
}

func rpcError(err error) error {
	var validation *service.ValidationError
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	case errors.As(err, &validation), errors.Is(err, service.ErrInvalidPeriod):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, service.ErrBudgetExceeded):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		log.Printf("Ledger error: %v", err)
		return status.Error(codes.Internal, "internal server error")
	}
}

func (*server) Ping(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

func transaction(in *pb.CreateTransactionRequest) domain.Transaction {
	return domain.Transaction{Amount: in.GetAmount(), Category: in.GetCategory(), Description: in.GetDescription(), Date: in.GetDate()}
}

func message(tx domain.Transaction) *pb.Transaction {
	return &pb.Transaction{Id: int64(tx.ID), Amount: tx.Amount, Category: tx.Category, Description: tx.Description, Date: tx.Date}
}

func (s *server) AddTransaction(ctx context.Context, in *pb.CreateTransactionRequest) (*pb.Transaction, error) {
	tx, err := s.svc.AddTransaction(ctx, transaction(in))
	if err != nil {
		return nil, rpcError(err)
	}
	return message(tx), nil
}

func (s *server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*pb.ListTransactionsResponse, error) {
	list, err := s.svc.ListTransactions(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListTransactionsResponse{}
	for _, tx := range list {
		out.Transactions = append(out.Transactions, message(tx))
	}
	return out, nil
}

func budget(b domain.Budget) *pb.Budget {
	return &pb.Budget{Category: b.Category, Limit: b.Limit, Period: b.Period}
}

func (s *server) SetBudget(ctx context.Context, in *pb.CreateBudgetRequest) (*pb.Budget, error) {
	b := domain.Budget{Category: in.Category, Limit: in.Limit, Period: service.BudgetPeriod}
	if err := s.svc.SetBudget(ctx, b); err != nil {
		return nil, rpcError(err)
	}
	return budget(b), nil
}

func (s *server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*pb.ListBudgetsResponse, error) {
	list, err := s.svc.ListBudgets(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListBudgetsResponse{}
	for _, b := range list {
		out.Budgets = append(out.Budgets, budget(b))
	}
	return out, nil
}

func (s *server) GetReportSummary(ctx context.Context, in *pb.ReportSummaryRequest) (*pb.ReportSummaryResponse, error) {
	report, err := s.svc.GetReportSummary(ctx, in.From, in.To)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ReportSummaryResponse{From: report.From, To: report.To, Total: report.Total}
	for _, ct := range report.ByCategory {
		out.ByCategory = append(out.ByCategory, &pb.CategoryTotal{Category: ct.Category, Total: ct.Total})
	}
	return out, nil
}

func (s *server) ImportTransactions(ctx context.Context, in *pb.ImportTransactionsRequest) (*pb.ImportTransactionsResponse, error) {
	if in.Workers < 1 || in.Workers > service.MaxWorkers {
		return nil, status.Errorf(codes.InvalidArgument, "workers must be an integer from 1 to %d", service.MaxWorkers)
	}
	txs := make([]domain.Transaction, len(in.Transactions))
	for i, tx := range in.Transactions {
		txs[i] = transaction(tx)
	}
	summary, err := s.svc.ImportTransactions(ctx, txs, int(in.Workers))
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ImportTransactionsResponse{Accepted: summary.Accepted, Rejected: summary.Rejected}
	for _, item := range summary.Errors {
		out.Errors = append(out.Errors, &pb.ImportError{Index: int64(item.Index), Error: status.Convert(rpcError(item.Err)).Message()})
	}
	return out, nil
}
