package api

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start))
	})
}

func JSONContentTypeMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		next.ServeHTTP(w, r)
	})
}

const DefaultTimeout = 2 * time.Second

// Only the middleware writes to the client. A late response stays in this buffer.
type bufferedResponse struct {
	header http.Header
	status int
	bytes.Buffer
}

func (b *bufferedResponse) Header() http.Header { return b.header }
func (b *bufferedResponse) WriteHeader(code int) {
	if b.status == 0 {
		b.status = code
	}
}
func (b *bufferedResponse) Write(p []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	return b.Buffer.Write(p)
}

func TimeoutMiddleware(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		if ctx.Err() != nil {
			writeTimeout(w)
			return
		}

		response := &bufferedResponse{header: w.Header().Clone()}
		req := r.WithContext(ctx)
		done := make(chan any, 1)
		go func() {
			defer func() { done <- recover() }()
			next.ServeHTTP(response, req)
		}()
		select {
		case <-ctx.Done():
			writeTimeout(w)
		case failure := <-done:
			if failure != nil {
				panic(failure)
			}
			if ctx.Err() != nil {
				writeTimeout(w)
				return
			}
			for key, values := range response.header {
				w.Header()[key] = values
			}
			if response.status != 0 {
				w.WriteHeader(response.status)
			}
			_, _ = w.Write(response.Bytes())
		}
	})
}

func writeTimeout(w http.ResponseWriter) {
	writeError(w, http.StatusGatewayTimeout, "request timed out or canceled")
}
