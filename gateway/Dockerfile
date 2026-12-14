FROM golang:1.27 AS builder
WORKDIR /src/gateway

COPY ledger/go.mod ledger/go.sum ../ledger/
COPY gateway/go.mod gateway/go.sum ./
RUN go mod download

COPY ledger/ ../ledger/
COPY gateway/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway .

FROM alpine:3.23 AS runner
WORKDIR /app
COPY --from=builder /out/gateway ./
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["./gateway"]
