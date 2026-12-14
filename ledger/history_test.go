package main

import (
	"context"
	"net"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"

	"ledger/dbtest"
	"ledger/internal/rpc"
	"ledger/internal/service"
	pb "ledger/ledger/v1"
)

// Exercise the actual interceptor, protobuf encoding and PostgreSQL cursor,
// including two pages with identical dates and a separate owner.
func TestPrivateHistoryRPC(t *testing.T) {
	server := rpc.NewServer(dbtest.NewService(t, nil))
	listener := bufconn.Listen(1 << 20)
	go server.Serve(listener)
	defer server.Stop()
	conn, err := grpc.NewClient("passthrough:///ledger", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := pb.NewLedgerServiceClient(conn)
	empty := new(emptypb.Empty)
	if _, err := client.Ping(t.Context(), empty); err != nil {
		t.Fatal(err)
	}
	if _, err := client.HistoryPage(t.Context(), &pb.HistoryRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("missing owner: %v", err)
	}
	ctx := metadata.AppendToOutgoingContext(t.Context(), "x-user-id", "17")
	other := metadata.AppendToOutgoingContext(t.Context(), "x-user-id", "18")
	b, err := client.SetBudget(ctx, &pb.CreateBudgetRequest{Category: " food ", LimitDecimal: "2.00"})
	if err != nil || b.Category != "food" {
		t.Fatal(b, err)
	}
	if budgets, err := client.ListBudgets(ctx, empty); err != nil || len(budgets.Budgets) != 1 {
		t.Fatal(budgets, err)
	}
	const date = "2026-03-01"
	item := &pb.CreateTransactionRequest{Category: "food", AmountDecimal: "0.01", Date: date}
	if _, err := client.AddTransaction(ctx, item); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AddTransaction(other, item); err != nil {
		t.Fatal(err)
	}
	batch := &pb.ImportTransactionsRequest{Workers: 4}
	for range service.PageSize {
		batch.Transactions = append(batch.Transactions, item)
	}
	batch.Transactions = append(batch.Transactions, &pb.CreateTransactionRequest{AmountDecimal: "0.001"})
	result, err := client.ImportTransactions(ctx, batch)
	if err != nil || result.Accepted != service.PageSize || result.Rejected != 1 || result.Errors[0].Index != service.PageSize {
		t.Fatal(result, err)
	}
	first, err := client.HistoryPage(ctx, &pb.HistoryRequest{})
	if err != nil || len(first.Transactions) != service.PageSize || first.NextId == 0 {
		t.Fatal("first page", err)
	}
	cursor := &pb.HistoryRequest{BeforeDate: first.NextDate, BeforeId: first.NextId}
	last, err := client.HistoryPage(ctx, cursor)
	if err != nil || len(last.Transactions) != 1 || last.Transactions[0].Id >= first.NextId || last.NextId != 0 {
		t.Fatal("last page", err)
	}
	cursor.Csv = true
	tail, err := client.HistoryPage(ctx, cursor)
	if err != nil || string(tail.Csv) != "0.01,food,,2026-03-01\n" {
		t.Fatal(tail, err)
	}
	if rows, err := client.ListTransactions(other, empty); err != nil || len(rows.Transactions) != 1 {
		t.Fatal(rows, err)
	}
	report, err := client.GetReportSummary(ctx, &pb.ReportSummaryRequest{From: date, To: date})
	if err != nil || report.Total != 1.29 || len(report.ByCategory) != 1 || report.ByCategory[0].GetBudgetPercent() != 64.5 {
		t.Fatal(report, err)
	}
	data, err := client.ExportCSV(ctx, empty)
	if err != nil || strings.Count(string(data.Data), "\n") != service.PageSize+2 {
		t.Fatal("export", err)
	}
	imported, err := client.ImportCSV(ctx, data)
	if err != nil || imported.Accepted != 71 || imported.Rejected != 58 {
		t.Fatal(imported, err)
	}
}
