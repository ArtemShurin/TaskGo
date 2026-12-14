FROM golang:1.27 AS builder
WORKDIR /src/ledger

COPY go.mod go.sum ./
RUN go mod download

COPY . ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ledger .

FROM alpine:3.23 AS runner
WORKDIR /app
COPY --from=builder /out/ledger ./
COPY budgets.json ./
USER 65532:65532
EXPOSE 50051
ENTRYPOINT ["./ledger"]
