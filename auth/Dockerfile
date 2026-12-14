FROM golang:1.27 AS builder
WORKDIR /src/auth

COPY go.mod go.sum ./
RUN go mod download

COPY . ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/auth .

FROM alpine:3.23 AS runner
WORKDIR /app
COPY --from=builder /out/auth ./
USER 65532:65532
EXPOSE 50052
ENTRYPOINT ["./auth"]
