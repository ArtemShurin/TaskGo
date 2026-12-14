package rpc

import (
	"context"

	"ledger/internal/service"
	pb "ledger/ledger/v1"
)

func (s *server) HistoryPage(ctx context.Context, in *pb.HistoryRequest) (*pb.HistoryResponse, error) {
	list, err := s.svc.HistoryPage(ctx, in.BeforeDate, in.BeforeId)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.HistoryResponse{}
	if in.Csv {
		out.Csv, err = service.EncodeCSV(ctx, list, in.BeforeId == 0)
		if err != nil {
			return nil, rpcError(err)
		}
	} else {
		for _, tx := range list {
			out.Transactions = append(out.Transactions, message(tx))
		}
	}
	if len(list) == service.PageSize {
		last := list[len(list)-1]
		out.NextDate, out.NextId = last.Date, int64(last.ID)
	}
	return out, nil
}
