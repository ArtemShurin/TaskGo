FROM golang:1.27 AS builder
WORKDIR /src/ledger

COPY ledger/go.mod ledger/go.sum ./
RUN go mod download

COPY ledger/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ledger .

FROM alpine:3.23 AS runner
WORKDIR /app
COPY --from=builder /out/ledger ./
COPY ledger/budgets.json ./
USER 65532:65532
ENTRYPOINT ["./ledger"]
