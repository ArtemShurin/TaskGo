package api

import (
	"bytes"
	"io"
	"net/http"

	pb "gateway/ledger/v1"
)

func (h handlers) importCSV(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil {
		writeError(w, 400, "expected CSV up to 2 MiB")
		return
	}
	result, err := h.svc.ImportCSV(r.Context(), &pb.CSVFile{Data: data})
	if err != nil {
		writeRPCError(w, r, err)
		return
	}
	writeImport(w, result)
}

func (h handlers) exportCSV(w http.ResponseWriter, r *http.Request) {
	var data bytes.Buffer
	err := h.history(r, true, func(page *pb.HistoryResponse) { data.Write(page.Csv) })
	if err != nil {
		writeRPCError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="transactions.csv"`)
	w.Write(data.Bytes())
}

// Collect before writing HTTP headers so a failed page can still return a JSON error.
func (h handlers) history(r *http.Request, csv bool, visit func(*pb.HistoryResponse)) error {
	req := &pb.HistoryRequest{Csv: csv}
	for {
		page, err := h.svc.HistoryPage(r.Context(), req)
		if err != nil {
			return err
		}
		visit(page)
		if page.NextId == 0 {
			return nil
		}
		req.BeforeDate, req.BeforeId = page.NextDate, page.NextId
	}
}
