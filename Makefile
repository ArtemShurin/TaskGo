-include .env
DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable
PROTO = ledger/v1/ledger.proto
GOOSE = goose -dir ./ledger/migrations postgres "$(DATABASE_URL)"

.PHONY: coverage build test migrate-up migrate-down compose-up compose-down logs proto
build:
	cd auth && go build -o ../bin/auth$(shell go env GOEXE) .
	cd ledger && go build -o ../bin/ledger$(shell go env GOEXE) .
	cd gateway && go build -o ../bin/gateway$(shell go env GOEXE) .

test:
	cd auth && go test -count=1 ./...
	cd ledger && go test -count=1 ./...
	cd gateway && go test -count=1 ./...

coverage:
	cd auth && go test -count=1 -coverpkg=./... -coverprofile=cover.out ./...
	cd ledger && go test -count=1 -coverpkg=./... -coverprofile=cover.out ./...
	cd gateway && go test -count=1 -coverpkg=./... -coverprofile=cover.out ./...
	go run scripts/coverage.go
	go tool cover -func=cover.out

migrate-up:
ifeq ($(USE_COMPOSE_DB),1)
	docker compose up -d --wait db
endif
	@$(GOOSE) up

migrate-down:
	@$(GOOSE) down

compose-up:
	docker compose up -d --build --wait

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway ledger auth db

proto:
	protoc -I proto --go_out=ledger --go_opt=paths=source_relative --go-grpc_out=ledger --go-grpc_opt=paths=source_relative $(PROTO)
	protoc -I proto --go_out=gateway --go_opt=paths=source_relative --go-grpc_out=gateway --go-grpc_opt=paths=source_relative $(PROTO)
	protoc -I proto --go_out=auth --go_opt=paths=source_relative --go-grpc_out=auth --go-grpc_opt=paths=source_relative auth/v1/auth.proto
	protoc -I proto --go_out=gateway --go_opt=paths=source_relative --go-grpc_out=gateway --go-grpc_opt=paths=source_relative auth/v1/auth.proto
