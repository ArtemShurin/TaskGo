package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	pb "gateway/ledger/v1"
	"google.golang.org/grpc"
)

type slowService struct{ pb.LedgerServiceClient }

func (slowService) GetReportSummary(ctx context.Context, in *pb.ReportSummaryRequest, opts ...grpc.CallOption) (*pb.ReportSummaryResponse, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestReportDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		rec := doRequest(t, slowService{}, http.MethodGet, "/api/reports/summary?from=2025-01-01&to=2025-01-31", "")
		assertStatus(t, rec, 504)
		assertErrorBody(t, rec, "request timed out or canceled")
		if time.Since(start) != 2*time.Second {
			t.Fatal("unexpected default timeout")
		}
	})
}

func TestTimeoutDiscardsPartialResponse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		finished := make(chan struct{})
		start := time.Now()
		h := TimeoutMiddleware(time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer close(finished)
			w.WriteHeader(201)
			w.Write([]byte("partial"))
			<-r.Context().Done()
			time.Sleep(time.Second)
			w.Write([]byte("late"))
		}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if time.Since(start) != time.Millisecond {
			t.Fatal("response waited for the late handler")
		}
		<-finished
		assertStatus(t, rec, 504)
		assertErrorBody(t, rec, "request timed out or canceled")
	})
}

func TestCanceledRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, path := range []string{"/ping", "/api/budgets", "/api/transactions", "/api/reports/summary"} {
		rec := httptest.NewRecorder()
		NewRouter(nil, nil, testKey, DefaultTimeout).ServeHTTP(rec, httptest.NewRequestWithContext(ctx, "GET", path, nil))
		assertStatus(t, rec, 504)
		assertErrorBody(t, rec, "request timed out or canceled")
	}
}
